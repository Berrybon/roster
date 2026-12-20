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
        if login.waitForExistence(timeout: 5) {
            let server = app.textFields["https://roster.example.com"]
            server.tap()
            server.typeText(env["DEMO_URL"] ?? "")
            let user = app.textFields["Benutzername"]
            user.tap()
            user.typeText(env["DEMO_USER"] ?? "")
            let pass = app.secureTextFields["Passwort"]
            pass.tap()
            pass.typeText(env["DEMO_PASSWORD"] ?? "")
            login.tap()
        }

        // 1. Übersicht
        XCTAssertTrue(app.tabBars.buttons["Übersicht"].waitForExistence(timeout: 30))
        app.tabBars.buttons["Übersicht"].tap()
        sleep(4)
        shot(app, "01-uebersicht")

        // 2. Geräteliste
        app.tabBars.buttons["Geräte"].tap()
        let firstDevice = app.cells.firstMatch
        XCTAssertTrue(firstDevice.waitForExistence(timeout: 20))
        sleep(2)
        shot(app, "02-geraete")

        // 3. Gerätedetail
        firstDevice.tap()
        XCTAssertTrue(app.buttons["Terminal"].waitForExistence(timeout: 20))
        sleep(3)
        shot(app, "03-geraet")

        // 4. Terminal: Prompt abwarten, einen harmlosen Befehl zeigen.
        app.buttons["Terminal"].tap()
        XCTAssertTrue(app.buttons["Schließen"].waitForExistence(timeout: 10))
        sleep(6)
        // Tippen ins Terminal ist Kür: scheitert es, gibt es den Screenshot trotzdem.
        continueAfterFailure = true
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        sleep(1)
        app.typeText("uptime && df -h /\n")
        sleep(3)
        shot(app, "04-terminal")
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
