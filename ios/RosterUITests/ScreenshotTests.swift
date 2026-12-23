import XCTest

// Erzeugt die App-Store-Screenshots gegen die Demo-Instanz. Läuft nur im CI-Workflow
// „iOS App Store“ (Simulator 6,9"); Zugangsdaten und Zielordner kommen per
// TEST_RUNNER_-Umgebungsvariablen von xcodebuild:
//   SCREENSHOT_DIR, DEMO_URL, DEMO_USER, DEMO_PASSWORD
final class ScreenshotTests: XCTestCase {
    private var outDir: URL!
    private let env = ProcessInfo.processInfo.environment

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard let dir = env["SCREENSHOT_DIR"], !dir.isEmpty else {
            throw XCTSkip("SCREENSHOT_DIR nicht gesetzt")
        }
        outDir = URL(fileURLWithPath: dir)
        try FileManager.default.createDirectory(at: outDir, withIntermediateDirectories: true)
    }

    func testAppStoreScreenshots() throws {
        let app = XCUIApplication()
        app.launch()

        // Anmelden, falls noch kein Token im Schlüsselbund liegt.
        let login = app.buttons["Anmelden"]
        if login.waitForExistence(timeout: 20) {
            fill(app.textFields["https://roster.example.com"], env["DEMO_URL"] ?? "")
            fill(app.textFields["Benutzername"], env["DEMO_USER"] ?? "")
            fill(app.secureTextFields["Passwort"], env["DEMO_PASSWORD"] ?? "")
            login.tap()
        }

        // 1. Übersicht
        XCTAssertTrue(app.tabBars.buttons["Übersicht"].waitForExistence(timeout: 60))
        app.tabBars.buttons["Übersicht"].tap()
        sleep(4)
        shot(app, "01-uebersicht")

        // 2. Geräteliste
        app.tabBars.buttons["Geräte"].tap()
        // Konkretes Demo-Gerät statt cells.firstMatch: die Zellen-Abfrage läuft auf
        // langsamen (Intel-)Simulatoren in ein Zeitlimit.
        let firstDevice = app.staticTexts["EMPFANG-01"]
        XCTAssertTrue(firstDevice.waitForExistence(timeout: 60))
        sleep(2)
        shot(app, "02-geraete")

        // 3. Gerätedetail
        firstDevice.tap()
        XCTAssertTrue(app.buttons["Terminal"].waitForExistence(timeout: 60))
        sleep(3)
        shot(app, "03-geraet")

        // 4. Terminal: Prompt abwarten, einen harmlosen Befehl zeigen.
        app.buttons["Terminal"].tap()
        XCTAssertTrue(app.buttons["Schließen"].waitForExistence(timeout: 30))
        sleep(6)
        // Tippen ins Terminal ist Kür: scheitert es, gibt es den Screenshot trotzdem.
        // Nur tippen, wenn die Bildschirmtastatur wirklich da ist – auf langsamen
        // Simulatoren bekommt das Terminal den Fokus manchmal nicht (typeText würde den
        // ganzen Test scheitern lassen).
        for _ in 0..<3 where app.keyboards.count == 0 {
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.4)).tap()
            _ = app.keyboards.firstMatch.waitForExistence(timeout: 5)
        }
        if app.keyboards.count > 0 {
            app.typeText("uptime && df -h /\n")
            sleep(3)
        }
        shot(app, "04-terminal")
    }

    /// Tippt in ein Feld, erst wenn es den Tastaturfokus hat – auf langsamen Simulatoren
    /// (Intel-Runner) kommt der Fokus nach dem Tap verzögert, typeText schlägt sonst fehl.
    private func fill(_ field: XCUIElement, _ text: String) {
        XCTAssertTrue(field.waitForExistence(timeout: 20))
        for _ in 0..<5 {
            field.tap()
            let deadline = Date().addingTimeInterval(4)
            while Date() < deadline {
                if (field.value(forKey: "hasKeyboardFocus") as? Bool) == true {
                    field.typeText(text)
                    return
                }
                usleep(200_000)
            }
        }
        field.typeText(text) // letzter Versuch, liefert die aussagekräftige Fehlermeldung
    }

    private func shot(_ app: XCUIApplication, _ name: String) {
        let png = app.windows.firstMatch.screenshot().pngRepresentation
        let url = outDir.appendingPathComponent("\(name).png")
        XCTAssertNoThrow(try png.write(to: url))
        let a = XCTAttachment(screenshot: app.screenshot())
        a.name = name
        a.lifetime = .keepAlways
        add(a)
    }
}
