import QtQuick 2.15
import QtTest 1.2
import "../ui/meteo.js" as M

// Decoding and French formatting, against a recorded Open-Meteo answer.
TestCase {
    id: test
    name: "Meteo"

    property string forecastText: ""
    property string geocodeText: ""

    function load(file, done) {
        const xhr = new XMLHttpRequest();
        xhr.onreadystatechange = () => {
            if (xhr.readyState === XMLHttpRequest.DONE)
                done(xhr.responseText);
        };
        xhr.open("GET", Qt.resolvedUrl("fixtures/" + file));
        xhr.send();
    }

    function initTestCase() {
        load("forecast.json", t => test.forecastText = t);
        load("geocode.json", t => test.geocodeText = t);
        tryVerify(() => test.forecastText !== "" && test.geocodeText !== "", 5000);
    }

    function test_forecast_url_asks_for_every_field() {
        const url = M.forecastUrl({ lat: 48.853412345, lon: 2.3488 });
        verify(url.indexOf("latitude=48.8534&longitude=2.3488") > 0, url);
        verify(url.indexOf("timeformat=unixtime") > 0);
        verify(url.indexOf("forecast_days=10") > 0);
        verify(url.indexOf("precipitation_probability") > 0);
        verify(url.indexOf("uv_index_max") > 0);
        verify(url.indexOf("sunrise") > 0);
    }

    function test_geocode_url_encodes_the_name() {
        compare(M.geocodeUrl("saint-étienne"),
            "https://geocoding-api.open-meteo.com/v1/search?name=saint-%C3%A9tienne&count=10&language=fr&format=json");
    }

    function test_parse_forecast() {
        const f = M.parseForecast(forecastText);
        compare(f.hours.length, 240);
        compare(f.days.length, 10);
        compare(f.offset, 3600);
        compare(f.soon.length, 8);
        verify(f.current.temp !== undefined);
        verify(f.days[0].sunrise < f.days[0].sunset);
        compare(M.hoursOfDay(f.hours, f.days[1]).length, 24);
    }

    function test_parse_forecast_rejects_errors() {
        let failed = false;
        try {
            M.parseForecast('{"error": true, "reason": "Latitude must be in range"}');
        } catch (e) {
            failed = true;
            compare(e.message, "Latitude must be in range");
        }
        verify(failed);
    }

    function test_parse_places() {
        const p = M.parsePlaces(geocodeText);
        compare(p[0].name, "Lyon");
        compare(p[0].detail, "Auvergne-Rhône-Alpes, France");
        compare(p[0].population, 520774);
        compare(M.parsePlaces("{}").length, 0);
    }

    function test_hour_index() {
        const f = M.parseForecast(forecastText);
        compare(M.hourIndex(f.hours, f.hours[5].t + 1800), 5);
        compare(M.hourIndex(f.hours, 0), 0);
    }

    function test_codes() {
        compare(M.codeText(0), "Ciel clair");
        compare(M.codeKind(95), "storm");
        compare(M.codeKind(1234), "cloudy");
        compare(M.codeText(1234), "Code 1234");
    }

    function test_times_use_the_place_offset() {
        // 2026-12-02 04:00 UTC is 05:00 in Paris in winter.
        compare(M.hhmm(1796184000, 3600), "05:00");
        compare(M.hourLabel(1796184000, 3600), "05 h");
        compare(M.shortDay(1796184000, 3600), "mer. 2");
        compare(M.longDay(1796184000, 3600), "mercredi 2 décembre");
        compare(M.dayTitle(1796184000, 3600, 1796184000), "Aujourd'hui");
        compare(M.dayTitle(1796184000 + 86400, 3600, 1796184000), "Demain");
        compare(M.dayTitle(1796184000 + 2 * 86400, 3600, 1796184000), "Vendredi");
        compare(M.dayHeading(1796184000 + 86400, 3600, 1796184000), "Demain, jeudi 3 décembre");
        compare(M.dayHeading(1796184000 + 3 * 86400, 3600, 1796184000), "Samedi 5 décembre");
    }

    function test_numbers() {
        compare(M.temp(-0.4), "0°");
        compare(M.temp(-2.6), "-3°");
        compare(M.mm(0), "0 mm");
        compare(M.mm(0.42), "0,4 mm");
        compare(M.mm(12.3), "12 mm");
        compare(M.kmh(12.6), "13 km/h");
        compare(M.group(1234567), "1 234 567");
        compare(M.duration(30721), "8 h 32");
        compare(M.uvText(6.2), "6 élevé");
    }

    function test_cardinal() {
        compare(M.cardinal(0), "N");
        compare(M.cardinal(170), "S");
        compare(M.cardinal(225), "SO");
        compare(M.cardinal(292), "O");
        compare(M.cardinal(350), "N");
    }

    function test_ago() {
        compare(M.ago(0, 30 * 1000), "à l'instant");
        compare(M.ago(0, 12 * 60 * 1000), "il y a 12 min");
        compare(M.ago(0, 3 * 3600 * 1000), "il y a 3 h");
        compare(M.ago(0, 50 * 3600 * 1000), "il y a 2 j");
    }

    function test_status_line() {
        compare(M.statusLine("Occitanie, France", "06:02", "il y a 3 min", false, ""),
            "Occitanie, France · synchro 06:02 (il y a 3 min)");
        compare(M.statusLine("Occitanie, France", "06:02", "il y a 2 h", false, "pas de réseau"),
            "Occitanie, France · hors ligne · 06:02");
        compare(M.statusLine("", "", "", false, "pas de réseau"), "hors ligne · aucune donnée en cache");
        compare(M.statusLine("Paris", "", "", true, ""), "Paris · chargement...");
    }

    function test_soon_text() {
        compare(M.soonText([{ rain: 0 }, { rain: 0 }]), "Sec");
        compare(M.soonText([{ rain: 0 }, { rain: 0 }, { rain: 0.2 }]), "Pluie dans 30 min");
        compare(M.soonText([{ rain: 0.2 }, { rain: 0.3 }]), "Pluie en cours, 0,5 mm");
    }
}
