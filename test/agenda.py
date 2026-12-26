# Differential test of the calendar reader. Claim being tested: for calendars built from the repeat rules, exceptions,
# moved and cancelled entries, whole days and time zones that Google, Outlook and iCloud publish, agenda.Between gives
# the same times as a second, independent implementation (recurring-ical-events with python-dateutil).
# Every calendar here is made up. Run from the repository: python3 test/agenda.py [how many] [seed]
# Needs: pip install recurring-ical-events==3.10.3 icalendar
import datetime as dt, json, os, random, subprocess, sys, tempfile

import icalendar, recurring_ical_events

N = int(sys.argv[1]) if len(sys.argv) > 1 else 2000
rnd = random.Random(int(sys.argv[2]) if len(sys.argv) > 2 else 1)
ZONES = ["Asia/Kolkata", "Europe/London", "America/New_York", "Australia/Sydney", "America/Sao_Paulo", "UTC"]
DAYS = ["MO", "TU", "WE", "TH", "FR", "SA", "SU"]
FROM, TO = dt.datetime(2026, 1, 1, tzinfo=dt.timezone.utc), dt.datetime(2028, 1, 1, tzinfo=dt.timezone.utc)


def stamp(t):
    return t.strftime("%Y%m%d") if type(t) is dt.date else t.strftime("%Y%m%dT%H%M%S")


def prop(name, t, zone):
    if type(t) is dt.date:
        return f"{name};VALUE=DATE:{stamp(t)}"
    if zone == "UTC":
        return f"{name}:{stamp(t)}Z"
    return f"{name};TZID={zone}:{stamp(t)}"


def rule(start):
    freq = rnd.choice(["DAILY", "WEEKLY", "MONTHLY", "YEARLY"])
    parts = [f"FREQ={freq}"]
    if rnd.random() < 0.4:
        parts.append(f"INTERVAL={rnd.randint(2, 4)}")
    if freq == "WEEKLY" and rnd.random() < 0.6:
        days = set(rnd.sample(DAYS, rnd.randint(1, 3))) | {DAYS[start.weekday()]}
        parts.append("BYDAY=" + ",".join(sorted(days, key=DAYS.index)))
        if rnd.random() < 0.3:
            parts.append("WKST=SU")
    if freq == "MONTHLY":
        r = rnd.random()
        if r < 0.3:
            parts.append(f"BYDAY={(start.day - 1) // 7 + 1}{DAYS[start.weekday()]}")
        elif r < 0.45 and (start + dt.timedelta(days=7)).month != start.month:
            parts.append(f"BYDAY=-1{DAYS[start.weekday()]}")
        elif r < 0.6:
            parts.append(f"BYMONTHDAY={start.day}")
    return parts, freq


def calendar(i):
    zone = rnd.choice(ZONES)
    days = rnd.random() < 0.2
    start = dt.date(2025, 6, 1) + dt.timedelta(days=rnd.randrange(600))
    if not days:
        # night hours too, where clocks change
        start = dt.datetime.combine(start, dt.time(rnd.choice([0, 1, 2, 3, 9, 12, 18, 23]), rnd.choice([0, 15, 30, 45])))
    length = dt.timedelta(days=rnd.randint(1, 3)) if days else dt.timedelta(minutes=rnd.choice([0, 30, 60, 90, 1500]))
    lines = ["UID:e%d" % i, "DTSTAMP:20260101T000000Z", "SUMMARY:Made up %d" % i, prop("DTSTART", start, zone),
             prop("DTEND", start + length, zone)]
    more = []
    if rnd.random() < 0.85:
        parts, freq = rule(start)
        r = rnd.random()
        if r < 0.3:
            parts.append(f"COUNT={rnd.randint(1, 30)}")
        elif r < 0.6:
            until = start + dt.timedelta(days=rnd.randint(1, 700))
            parts.append("UNTIL=" + (stamp(until) if days else stamp(until) + "Z"))
        lines.append("RRULE:" + ";".join(parts))
        # exceptions and moved or cancelled times are taken from times the rule really gives
        from dateutil.rrule import rrulestr
        first = start if not days else dt.datetime.combine(start, dt.time())
        text = ";".join(p for p in parts if not p.startswith("UNTIL="))
        if not any(p.startswith("COUNT=") for p in parts):
            text += ";COUNT=12"
        given = list(rrulestr(text, dtstart=first))[1:12]
        if days:
            given = [g.date() for g in given]
        rnd.shuffle(given)
        if given and rnd.random() < 0.5:
            for g in given[: rnd.randint(1, 2)]:
                lines.append(prop("EXDATE", g, zone))
            given = given[2:]
        if given and rnd.random() < 0.4:
            g = given[0]
            moved = g + dt.timedelta(days=rnd.randint(-3, 3))
            if not days:
                moved += dt.timedelta(hours=rnd.choice([0, 1, 5]))
            more = ["UID:e%d" % i, "DTSTAMP:20260101T000000Z", "SUMMARY:Moved %d" % i, prop("RECURRENCE-ID", g, zone),
                    prop("DTSTART", moved, zone), prop("DTEND", moved + length, zone)]
            if rnd.random() < 0.3:
                more.append("STATUS:CANCELLED")
    elif rnd.random() < 0.5:
        lines.append(prop("RDATE", start + dt.timedelta(days=rnd.randint(1, 60)), zone))
    events = [lines] + ([more] if more else [])
    body = "".join("\r\n".join(["BEGIN:VEVENT", *e, "END:VEVENT"]) + "\r\n" for e in events)
    return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//made up//EN\r\n" + body + "END:VCALENDAR\r\n"


def lengths(text):
    """The exact length of each timed entry of a calendar, by title."""
    out = {}
    for e in icalendar.Calendar.from_ical(text).walk("VEVENT"):
        a, b = e["DTSTART"].dt, e["DTEND"].dt
        if type(a) is not dt.date:
            out[str(e["SUMMARY"])] = int(b.timestamp() - a.timestamp())
    return out


def theirs(text):
    cal = icalendar.Calendar.from_ical(text)
    out = []
    for e in recurring_ical_events.of(cal).between(FROM, TO):
        if str(e.get("STATUS", "")) == "CANCELLED":
            continue
        a, b = e["DTSTART"].dt, e["DTEND"].dt
        if type(a) is dt.date:
            out.append([str(e["SUMMARY"]), a.isoformat(), b.isoformat()])
        else:
            out.append([str(e["SUMMARY"]), int(a.timestamp()), int(b.timestamp())])
    return out


with tempfile.TemporaryDirectory() as d:
    made = {}
    for i in range(N):
        made["%05d.ics" % i] = calendar(i)
        with open(os.path.join(d, "%05d.ics" % i), "w", newline="") as f:
            f.write(made["%05d.ics" % i])
    subprocess.run(["go", "test", "-count=1", "-run", "^TestDump$", "./agenda"], check=True, env={**os.environ, "AGENDA_DIR": d})
    with open(os.path.join(d, "go.json")) as f:
        ours = json.load(f)
    # Lengths are judged by the standard, not by the other implementation: RFC 5545 3.8.5.3 gives every time of a
    # repeating timed entry the same exact length. The other one keeps the wall-clock length across a clock change,
    # so there the two ends may differ, by the size of the change. Starts and titles must agree everywhere.
    differ, times, failed, clock = [], 0, 0, 0
    for name, text in made.items():
        try:
            want = sorted(theirs(text), key=repr)
        except Exception as err:
            failed += 1
            continue
        got = sorted(ours[name]["events"], key=repr)
        times += len(want)
        ok = [x[:2] for x in got] == [x[:2] for x in want] and not ours[name]["left"]
        if ok:
            exact = lengths(text)
            for a, b in zip(got, want):
                if type(a[1]) is str:
                    ok = ok and a[2] == b[2]
                elif a[2] - a[1] != exact[a[0]]:
                    ok = False
                elif a[2] != b[2]:
                    clock += 1
                    ok = ok and abs(a[2] - b[2]) in (1800, 3600, 7200)  # two changes when the first one spans one too
        if not ok:
            differ.append((name, text, got, want, ours[name]["left"]))
    print(f"{N} made-up calendars, {times} times; {len(differ)} calendars differ; {failed} the other implementation could not read; "
          f"{clock} ends differ only by a clock change, where ours is the standard's exact length")
    for name, text, got, want, left in differ[: int(os.environ.get("SHOW", "0"))]:
        print("-----", name, "left", left)
        print(text)
        print("only ours:", [x for x in got if x not in want][:5])
        print("only theirs:", [x for x in want if x not in got][:5])
    sys.exit(1 if differ else 0)
