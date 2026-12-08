.pragma library

// Open-Meteo requests, decoding of the answers and French formatting. No
// QML here, so the tests call these functions directly.

var forecastBase = "https://api.open-meteo.com/v1/forecast";
var geocodeBase = "https://geocoding-api.open-meteo.com/v1/search";

var currentFields = ["temperature_2m", "apparent_temperature", "relative_humidity_2m", "is_day", "precipitation",
    "weather_code", "cloud_cover", "pressure_msl", "wind_speed_10m", "wind_direction_10m", "wind_gusts_10m"];
var hourlyFields = ["temperature_2m", "apparent_temperature", "precipitation_probability", "precipitation",
    "weather_code", "wind_speed_10m", "wind_direction_10m", "wind_gusts_10m", "uv_index", "is_day",
    "relative_humidity_2m"];
var dailyFields = ["weather_code", "temperature_2m_max", "temperature_2m_min", "precipitation_sum",
    "precipitation_probability_max", "precipitation_hours", "wind_speed_10m_max", "wind_gusts_10m_max",
    "wind_direction_10m_dominant", "uv_index_max", "sunrise", "sunset", "daylight_duration"];

var defaultPlace = { name: "Paris", detail: "Île-de-France, France", lat: 48.8534, lon: 2.3488 };

function round4(v) {
    return Math.round(v * 10000) / 10000;
}

// Times come back as Unix seconds; utc_offset_seconds turns them into the
// place's wall clock, read with the UTC getters of Date.
function forecastUrl(place) {
    return forecastBase + "?latitude=" + round4(place.lat) + "&longitude=" + round4(place.lon)
        + "&timezone=auto&timeformat=unixtime&forecast_days=10"
        + "&current=" + currentFields.join(",")
        + "&hourly=" + hourlyFields.join(",")
        + "&daily=" + dailyFields.join(",")
        + "&minutely_15=precipitation&forecast_minutely_15=8";
}

function geocodeUrl(name) {
    return geocodeBase + "?name=" + encodeURIComponent(name) + "&count=10&language=fr&format=json";
}

function placeKey(place) {
    return round4(place.lat) + "," + round4(place.lon);
}

// Geocoding results as places: name, a line saying where it is, position.
function parsePlaces(text) {
    var data = JSON.parse(text);
    var out = [];
    var results = data.results || [];
    for (var i = 0; i < results.length; i++) {
        var r = results[i];
        var parts = [];
        if (r.admin1)
            parts.push(r.admin1);
        if (r.country)
            parts.push(r.country);
        out.push({
            name: r.name,
            detail: parts.join(", "),
            lat: r.latitude,
            lon: r.longitude,
            population: r.population || 0,
            elevation: r.elevation === undefined ? null : r.elevation
        });
    }
    return out;
}

function column(block, name, i) {
    var c = block[name];
    if (!c || i >= c.length || c[i] === null || c[i] === undefined)
        return null;
    return c[i];
}

// Reshapes the column-oriented answer into rows and checks that it holds
// what the views need. Throws on anything unusable.
function parseForecast(text) {
    var d = typeof text === "string" ? JSON.parse(text) : text;
    if (d.error)
        throw new Error(d.reason || "erreur Open-Meteo");
    if (!d.current || !d.hourly || !d.daily || !d.hourly.time || !d.daily.time)
        throw new Error("réponse incomplète");
    var offset = d.utc_offset_seconds || 0;
    var hours = [];
    for (var i = 0; i < d.hourly.time.length; i++) {
        hours.push({
            t: d.hourly.time[i],
            temp: column(d.hourly, "temperature_2m", i),
            feels: column(d.hourly, "apparent_temperature", i),
            prob: column(d.hourly, "precipitation_probability", i),
            rain: column(d.hourly, "precipitation", i),
            code: column(d.hourly, "weather_code", i),
            wind: column(d.hourly, "wind_speed_10m", i),
            dir: column(d.hourly, "wind_direction_10m", i),
            gust: column(d.hourly, "wind_gusts_10m", i),
            uv: column(d.hourly, "uv_index", i),
            day: column(d.hourly, "is_day", i) !== 0,
            humidity: column(d.hourly, "relative_humidity_2m", i)
        });
    }
    var days = [];
    for (var j = 0; j < d.daily.time.length; j++) {
        days.push({
            t: d.daily.time[j],
            code: column(d.daily, "weather_code", j),
            max: column(d.daily, "temperature_2m_max", j),
            min: column(d.daily, "temperature_2m_min", j),
            rain: column(d.daily, "precipitation_sum", j),
            prob: column(d.daily, "precipitation_probability_max", j),
            rainHours: column(d.daily, "precipitation_hours", j),
            wind: column(d.daily, "wind_speed_10m_max", j),
            gust: column(d.daily, "wind_gusts_10m_max", j),
            dir: column(d.daily, "wind_direction_10m_dominant", j),
            uv: column(d.daily, "uv_index_max", j),
            sunrise: column(d.daily, "sunrise", j),
            sunset: column(d.daily, "sunset", j),
            daylight: column(d.daily, "daylight_duration", j)
        });
    }
    var c = d.current;
    var soon = [];
    if (d.minutely_15 && d.minutely_15.time) {
        for (var k = 0; k < d.minutely_15.time.length; k++)
            soon.push({ t: d.minutely_15.time[k], rain: column(d.minutely_15, "precipitation", k) });
    }
    return {
        offset: offset,
        timezone: d.timezone || "",
        elevation: d.elevation,
        current: {
            t: c.time,
            temp: c.temperature_2m,
            feels: c.apparent_temperature,
            humidity: c.relative_humidity_2m,
            day: c.is_day !== 0,
            rain: c.precipitation,
            code: c.weather_code,
            cloud: c.cloud_cover,
            pressure: c.pressure_msl,
            wind: c.wind_speed_10m,
            dir: c.wind_direction_10m,
            gust: c.wind_gusts_10m
        },
        soon: soon,
        hours: hours,
        days: days
    };
}

// Index of the hour that contains the given Unix time, or 0.
function hourIndex(hours, unix) {
    for (var i = hours.length - 1; i >= 0; i--) {
        if (hours[i].t <= unix)
            return i;
    }
    return 0;
}

// Index of the day that contains the given Unix time, or 0.
function dayIndex(days, unix) {
    return hourIndex(days, unix);
}

// Hours of one day of the forecast.
function hoursOfDay(hours, day) {
    var out = [];
    for (var i = 0; i < hours.length; i++) {
        if (hours[i].t >= day.t && hours[i].t < day.t + 86400)
            out.push(hours[i]);
    }
    return out;
}

// WMO weather interpretation codes used by Open-Meteo.
var codes = {
    0: ["Ciel clair", "clear"],
    1: ["Peu nuageux", "fair"],
    2: ["Partiellement nuageux", "partly"],
    3: ["Couvert", "cloudy"],
    45: ["Brouillard", "fog"],
    48: ["Brouillard givrant", "fog"],
    51: ["Bruine légère", "drizzle"],
    53: ["Bruine", "drizzle"],
    55: ["Bruine dense", "drizzle"],
    56: ["Bruine verglaçante", "sleet"],
    57: ["Bruine verglaçante dense", "sleet"],
    61: ["Pluie faible", "rain"],
    63: ["Pluie", "rain"],
    65: ["Pluie forte", "heavyrain"],
    66: ["Pluie verglaçante", "sleet"],
    67: ["Pluie verglaçante forte", "sleet"],
    71: ["Neige faible", "snow"],
    73: ["Neige", "snow"],
    75: ["Neige forte", "snow"],
    77: ["Grains de neige", "snow"],
    80: ["Averses faibles", "showers"],
    81: ["Averses", "showers"],
    82: ["Averses violentes", "heavyrain"],
    85: ["Averses de neige", "snow"],
    86: ["Fortes averses de neige", "snow"],
    95: ["Orage", "storm"],
    96: ["Orage avec grêle", "storm"],
    99: ["Orage avec forte grêle", "storm"]
};

function codeText(code) {
    var c = codes[code];
    return c ? c[0] : (code === null || code === undefined ? "" : "Code " + code);
}

// Name of the pictogram drawn by Picto.qml.
function codeKind(code) {
    var c = codes[code];
    return c ? c[1] : "cloudy";
}

var dayNames = ["dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"];
var dayShort = ["dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."];
var monthNames = ["janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre",
    "octobre", "novembre", "décembre"];

// Date object whose UTC fields hold the place's wall clock.
function local(unix, offset) {
    return new Date((unix + (offset || 0)) * 1000);
}

function pad(n) {
    return n < 10 ? "0" + n : "" + n;
}

function hhmm(unix, offset) {
    if (unix === null || unix === undefined)
        return "--:--";
    var d = local(unix, offset);
    return pad(d.getUTCHours()) + ":" + pad(d.getUTCMinutes());
}

function hourLabel(unix, offset) {
    return pad(local(unix, offset).getUTCHours()) + " h";
}

function shortDay(unix, offset) {
    var d = local(unix, offset);
    return dayShort[d.getUTCDay()] + " " + d.getUTCDate();
}

function longDay(unix, offset) {
    var d = local(unix, offset);
    return dayNames[d.getUTCDay()] + " " + d.getUTCDate() + " " + monthNames[d.getUTCMonth()];
}

// "Aujourd'hui", "Demain", then the short day name.
function dayTitle(unix, offset, nowUnix) {
    var a = local(unix, offset), b = local(nowUnix, offset);
    var da = Date.UTC(a.getUTCFullYear(), a.getUTCMonth(), a.getUTCDate());
    var db = Date.UTC(b.getUTCFullYear(), b.getUTCMonth(), b.getUTCDate());
    var diff = Math.round((da - db) / 86400000);
    if (diff === 0)
        return "Aujourd'hui";
    if (diff === 1)
        return "Demain";
    var name = dayNames[a.getUTCDay()];
    return name.charAt(0).toUpperCase() + name.slice(1);
}

// "Aujourd'hui, mercredi 2 décembre", or "Samedi 5 décembre" past tomorrow.
function dayHeading(unix, offset, nowUnix) {
    var title = dayTitle(unix, offset, nowUnix);
    var date = longDay(unix, offset);
    if (title === "Aujourd'hui" || title === "Demain")
        return title + ", " + date;
    return date.charAt(0).toUpperCase() + date.slice(1);
}

function num(v, digits) {
    if (v === null || v === undefined || isNaN(v))
        return "-";
    return v.toFixed(digits || 0).replace(".", ",").replace(/^-0(,0+)?$/, "0$1");
}

// Thousands separated by a plain space, the only one every font has.
function group(n) {
    return String(Math.round(n)).replace(/\B(?=(\d{3})+(?!\d))/g, " ");
}

function temp(v) {
    if (v === null || v === undefined)
        return "-";
    return num(Math.round(v)) + "°";
}

function mm(v) {
    if (v === null || v === undefined)
        return "-";
    if (v === 0)
        return "0 mm";
    return num(v, v < 10 ? 1 : 0) + " mm";
}

function kmh(v) {
    return v === null || v === undefined ? "-" : num(Math.round(v)) + " km/h";
}

function pct(v) {
    return v === null || v === undefined ? "-" : Math.round(v) + " %";
}

// Direction the wind comes from, as the French compass point.
function cardinal(deg) {
    if (deg === null || deg === undefined)
        return "";
    var names = ["N", "NE", "E", "SE", "S", "SO", "O", "NO"];
    return names[Math.round(((deg % 360) + 360) % 360 / 45) % 8];
}

function uvText(v) {
    if (v === null || v === undefined)
        return "-";
    var r = Math.round(v);
    var level = r <= 2 ? "faible" : r <= 5 ? "modéré" : r <= 7 ? "élevé" : r <= 10 ? "très élevé" : "extrême";
    return r + " " + level;
}

function duration(seconds) {
    if (seconds === null || seconds === undefined)
        return "-";
    var m = Math.round(seconds / 60);
    return Math.floor(m / 60) + " h " + pad(m % 60);
}

// "à l'instant", "il y a 12 min", "il y a 3 h", "il y a 2 j".
function ago(fromMs, nowMs) {
    var s = Math.max(0, Math.round((nowMs - fromMs) / 1000));
    if (s < 60)
        return "à l'instant";
    if (s < 3600)
        return "il y a " + Math.floor(s / 60) + " min";
    if (s < 86400)
        return "il y a " + Math.floor(s / 3600) + " h";
    return "il y a " + Math.floor(s / 86400) + " j";
}

// Header line under the place name, in the wording shared by the tablet
// apps: "synchro HH:MM" when the last fetch worked, "hors ligne · HH:MM"
// when it failed and the cached forecast is shown. time is the tablet's
// clock time of the last successful fetch ("" if none), age its "il y a".
function statusLine(detail, time, age, loading, error) {
    var parts = detail ? [detail] : [];
    if (loading)
        parts.push("chargement...");
    if (error) {
        parts.push("hors ligne");
        parts.push(time ? time : "aucune donnée en cache");
    } else if (time) {
        parts.push("synchro " + time + (age ? " (" + age + ")" : ""));
    }
    return parts.join(" · ");
}

// What the next two hours of 15-minute precipitation say, in words.
function soonText(soon) {
    if (!soon || soon.length === 0)
        return "-";
    var total = 0, first = -1;
    for (var i = 0; i < soon.length; i++) {
        var r = soon[i].rain || 0;
        total += r;
        if (r > 0 && first < 0)
            first = i;
    }
    if (first < 0)
        return "Sec";
    if (first === 0)
        return "Pluie en cours, " + mm(total);
    return "Pluie dans " + first * 15 + " min";
}
