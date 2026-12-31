package remote

import (
	"bytes"
	"context"
	"encoding/binary"
	"image/jpeg"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"
)

func TestRFBServeHandshakeAndFrame(t *testing.T) {
	srv, cli := net.Pipe()
	defer cli.Close()

	go func() {
		_ = rfbServe(context.Background(), srv, newSyntheticSource(), slog.Default())
		srv.Close()
	}()

	_ = cli.SetDeadline(time.Now().Add(5 * time.Second))
	readN := func(n int) []byte {
		b := make([]byte, n)
		if _, err := io.ReadFull(cli, b); err != nil {
			t.Fatalf("read %d: %v", n, err)
		}
		return b
	}

	// ProtocolVersion
	if got := string(readN(12)); got != "RFB 003.008\n" {
		t.Fatalf("version: %q", got)
	}
	if _, err := cli.Write([]byte("RFB 003.008\n")); err != nil {
		t.Fatal(err)
	}
	// Security: [count=1, type=1]
	sec := readN(2)
	if sec[0] != 1 || sec[1] != 1 {
		t.Fatalf("security: %v", sec)
	}
	cli.Write([]byte{1}) // gewählter Typ
	readN(4)             // SecurityResult
	cli.Write([]byte{1}) // ClientInit shared
	// ServerInit
	w := int(binary.BigEndian.Uint16(readN(2)))
	h := int(binary.BigEndian.Uint16(readN(2)))
	if w != 1280 || h != 720 {
		t.Fatalf("dim %dx%d", w, h)
	}
	readN(16) // pixel format
	nameLen := int(binary.BigEndian.Uint32(readN(4)))
	readN(nameLen)

	// FramebufferUpdateRequest
	req := []byte{3, 0}
	req = append(req, 0, 0, 0, 0) // x,y
	req = binary.BigEndian.AppendUint16(req, uint16(w))
	req = binary.BigEndian.AppendUint16(req, uint16(h))
	if _, err := cli.Write(req); err != nil {
		t.Fatal(err)
	}
	// FramebufferUpdate
	upd := readN(4)
	if upd[0] != 0 {
		t.Fatalf("kein FramebufferUpdate: %d", upd[0])
	}
	if nr := binary.BigEndian.Uint16(upd[2:]); nr != 1 {
		t.Fatalf("num-rects %d", nr)
	}
	rect := readN(12)
	rw := int(binary.BigEndian.Uint16(rect[4:]))
	rh := int(binary.BigEndian.Uint16(rect[6:]))
	enc := binary.BigEndian.Uint32(rect[8:])
	if rw != w || rh != h || enc != 0 {
		t.Fatalf("rect %dx%d enc=%d", rw, rh, enc)
	}
	// Pixel lesen (w*h*4)
	if _, err := io.ReadFull(cli, make([]byte, w*h*4)); err != nil {
		t.Fatalf("pixel: %v", err)
	}
}

// TestRFBTightJPEG prüft, dass ein großer Bereich als gültiges Tight-JPEG
// gesendet wird (Format + dekodierbares JPEG), wenn der Client Tight anbietet.
func TestRFBTightJPEG(t *testing.T) {
	srv, cli := net.Pipe()
	defer cli.Close()
	go func() {
		_ = rfbServe(context.Background(), srv, newSyntheticSource(), slog.Default())
		srv.Close()
	}()

	_ = cli.SetDeadline(time.Now().Add(5 * time.Second))
	rd := func(n int) []byte { b := make([]byte, n); io.ReadFull(cli, b); return b }
	rd(12)
	cli.Write([]byte("RFB 003.008\n"))
	rd(2)
	cli.Write([]byte{1})
	rd(4)
	cli.Write([]byte{1})
	w := int(binary.BigEndian.Uint16(rd(2)))
	h := int(binary.BigEndian.Uint16(rd(2)))
	rd(16)
	rd(int(binary.BigEndian.Uint32(rd(4))))

	// SetEncodings: Tight(7) + Raw(0)
	se := []byte{2, 0}
	se = binary.BigEndian.AppendUint16(se, 2)
	se = binary.BigEndian.AppendUint32(se, 7)
	se = binary.BigEndian.AppendUint32(se, 0)
	cli.Write(se)

	// Voll-Update anfordern (nicht-incremental).
	req := []byte{3, 0, 0, 0, 0, 0}
	req = binary.BigEndian.AppendUint16(req, uint16(w))
	req = binary.BigEndian.AppendUint16(req, uint16(h))
	cli.Write(req)

	if upd := rd(4); upd[0] != 0 || binary.BigEndian.Uint16(upd[2:]) != 1 {
		t.Fatalf("kein Update: %v", upd)
	}
	rect := rd(12)
	if enc := binary.BigEndian.Uint32(rect[8:]); enc != 7 {
		t.Fatalf("erwartete Tight(7), bekam %d", enc)
	}
	if ctrl := rd(1); ctrl[0] != 0x90 {
		t.Fatalf("erwartete JPEG-Control 0x90, bekam 0x%x", ctrl[0])
	}
	// kompakte Länge lesen
	n := 0
	shift := 0
	for {
		b := rd(1)[0]
		n |= int(b&0x7f) << shift
		if b&0x80 == 0 {
			break
		}
		shift += 7
	}
	jpg := rd(n)
	img, err := jpeg.Decode(bytesReader(jpg))
	if err != nil {
		t.Fatalf("JPEG dekodieren: %v", err)
	}
	if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Fatalf("JPEG-Größe %v, erwartet %dx%d", img.Bounds(), w, h)
	}
}

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }

// noVNC verlangt Rot bei Shift 0 (RGBX) – Raw-Rechtecke müssen umgewandelt werden.
func TestPixelFormatNoVNC(t *testing.T) {
	novnc := []byte{32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16, 0, 0, 0}
	pf := parsePixelFormat(novnc)
	if pf == nil {
		t.Fatal("noVNC-Format nicht erkannt")
	}
	bgrx := []byte{0x10, 0x20, 0x30, 0} // B=0x10 G=0x20 R=0x30
	if got := pf.appendBGRX(nil, bgrx); !bytes.Equal(got[:3], []byte{0x30, 0x20, 0x10}) {
		t.Fatalf("RGBX erwartet, got % x", got)
	}
	if parsePixelFormat(rfbPixelFormat()) != nil {
		t.Fatal("eigenes Format sollte keine Umwandlung brauchen")
	}
	if parsePixelFormat([]byte{16, 16, 0, 1, 0, 31, 0, 63, 0, 31, 11, 5, 0, 0, 0, 0}) != nil {
		t.Fatal("16 bpp darf nicht angenommen werden")
	}
	var buf bytes.Buffer
	cur := []byte{1, 2, 3, 0, 4, 5, 6, 0}
	if err := writeRawRect(&buf, cur, 0, 0, 1, 0, 2, pf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), []byte{3, 2, 1, 0, 6, 5, 4, 0}) {
		t.Fatalf("raw: % x", buf.Bytes())
	}
}

// monSource: Testquelle mit zwei Monitoren unterschiedlicher Größe.
type monSource struct {
	cur  int
	w, h int
}

func (m *monSource) Bounds() (int, int)       { return m.w, m.h }
func (m *monSource) Close() error             { return nil }
func (m *monSource) Capture() ([]byte, error) { return make([]byte, m.w*m.h*4), nil }
func (m *monSource) Monitor() int             { return m.cur }
func (m *monSource) Monitors() []monitorInfo {
	return []monitorInfo{{W: 64, H: 32, Primary: true}, {W: 32, H: 16}}
}
func (m *monSource) SetMonitor(n int) {
	m.cur = n
	switch n {
	case 2:
		m.w, m.h = 32, 16
	case 0:
		m.w, m.h = 96, 32
	default:
		m.w, m.h = 64, 32
	}
}

// Monitorliste kommt im DesktopName, Wechsel per Steuerbefehl 6 meldet neue Größe.
func TestRFBMonitorSwitch(t *testing.T) {
	srv, cli := net.Pipe()
	defer cli.Close()
	src := &monSource{cur: 1, w: 64, h: 32}
	go func() { _ = rfbServe(context.Background(), srv, src, slog.Default()); srv.Close() }()
	_ = cli.SetDeadline(time.Now().Add(5 * time.Second))
	readN := func(n int) []byte {
		b := make([]byte, n)
		if _, err := io.ReadFull(cli, b); err != nil {
			t.Fatalf("read %d: %v", n, err)
		}
		return b
	}
	readN(12)
	cli.Write([]byte("RFB 003.008\n"))
	readN(2)
	cli.Write([]byte{1})
	readN(4)
	cli.Write([]byte{1})
	readN(4 + 16)
	readN(int(binary.BigEndian.Uint32(readN(4))))
	// SetEncodings: Raw + DesktopName
	enc := []byte{2, 0, 0, 2, 0, 0, 0, 0}
	enc = append(enc, 0xff, 0xff, 0xfe, 0xcd) // -307
	cli.Write(enc)
	req := []byte{3, 0, 0, 0, 0, 0, 0, 64, 0, 32}
	cli.Write(req)
	// erstes Update: DesktopName
	hdr := readN(4 + 12)
	if int32(binary.BigEndian.Uint32(hdr[12:])) != -307 {
		t.Fatalf("erwartet DesktopName, got % x", hdr)
	}
	name := string(readN(int(binary.BigEndian.Uint32(readN(4)))))
	if !bytes.Contains([]byte(name), []byte(`"monitors":[{"w":64,"h":32,"primary":true},{"w":32,"h":16}],"current":1`)) {
		t.Fatalf("name: %s", name)
	}
	// danach das Bild (Raw, ganzer Bereich)
	readN(4 + 12 + 64*32*4)
	// Monitor 2 wählen
	cli.Write([]byte{250, 6, 2})
	cli.Write([]byte{3, 1, 0, 0, 0, 0, 0, 64, 0, 32})
	// DesktopSize (neue Größe) …
	ds := readN(4 + 12)
	if int32(binary.BigEndian.Uint32(ds[12:])) != -223 || binary.BigEndian.Uint16(ds[8:]) != 32 || binary.BigEndian.Uint16(ds[10:]) != 16 {
		t.Fatalf("DesktopSize erwartet: % x", ds)
	}
	// … dann der neue Name mit current=2
	hdr = readN(4 + 12)
	if int32(binary.BigEndian.Uint32(hdr[12:])) != -307 {
		t.Fatalf("erwartet DesktopName nach Wechsel, got % x", hdr)
	}
	name = string(readN(int(binary.BigEndian.Uint32(readN(4)))))
	if !bytes.Contains([]byte(name), []byte(`"current":2`)) {
		t.Fatalf("name nach wechsel: %s", name)
	}
}
