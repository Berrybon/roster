package shared

import "strings"

// NormalizeImageRef bringt eine Image-Angabe in eine Vergleichsform, damit die Angabe eines
// Containers („docker.io/library/postgres:18“) zum lokalen Image („postgres“, Tag „18“) passt:
// Registry docker.io ergänzt, „library/“ für offizielle Images, Tag latest ergänzt, Digest
// (…@sha256:…) entfernt, klein geschrieben. Image-IDs (sha256:…) bleiben unverändert.
func NormalizeImageRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "sha256:") {
		return ref
	}
	if i := strings.Index(ref, "@"); i >= 0 {
		ref = ref[:i]
	}
	tag := "latest"
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		tag, ref = ref[i+1:], ref[:i]
	}
	reg := "docker.io"
	if first, rest, ok := strings.Cut(ref, "/"); ok && (strings.ContainsAny(first, ".:") || first == "localhost") {
		reg, ref = first, rest
	}
	if reg == "index.docker.io" || reg == "registry-1.docker.io" {
		reg = "docker.io"
	}
	if reg == "docker.io" && !strings.Contains(ref, "/") {
		ref = "library/" + ref
	}
	return strings.ToLower(reg + "/" + ref + ":" + tag)
}

// ImageRefMatches meldet, ob die Image-Angabe eines Containers das lokale Image repository:tag meint.
func ImageRefMatches(ref, repository, tag string) bool {
	if repository == "" || repository == "<none>" || tag == "" || tag == "<none>" {
		return false
	}
	return NormalizeImageRef(ref) == NormalizeImageRef(repository+":"+tag)
}

// ShortImageRef ist die kurze, übliche Schreibweise einer Image-Angabe ohne „docker.io/“ und
// „library/“ („docker.io/library/postgres:18“ → „postgres:18“), für Muster wie „postgres*“.
func ShortImageRef(ref string) string {
	n := NormalizeImageRef(ref)
	n = strings.TrimPrefix(n, "docker.io/")
	return strings.TrimPrefix(n, "library/")
}
