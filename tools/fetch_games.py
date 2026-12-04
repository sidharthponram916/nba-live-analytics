"""Fetch NBA play-by-play via nba_api and convert it to the project's canonical
JSONL event format (see internal/events/event.go). One file per game.

Examples:
    .venv/bin/python tools/fetch_games.py --game-id 0022501194
    .venv/bin/python tools/fetch_games.py --season 2025-26 --date 2026-04-12
    .venv/bin/python tools/fetch_games.py --season 2025-26 --limit 20
"""

import argparse
import json
import re
import sys
import time
import unicodedata
from pathlib import Path

from nba_api.stats.endpoints import boxscoretraditionalv3, leaguegamefinder, playbyplayv3

CLOCK_RE = re.compile(r"PT(\d+)M([\d.]+)S")
ASSIST_RE = re.compile(r"\(([^()]+?) \d+ AST\)")

SHOT_TYPES = {"Made Shot": "shot_made", "Missed Shot": "shot_missed"}
SIMPLE_TYPES = {
    "Rebound": "rebound",
    "Turnover": "turnover",
    "Foul": "foul",
    "Substitution": "substitution",
    "Timeout": "timeout",
    "Jump Ball": "jump_ball",
}


def fold(name):
    """Strip accents so 'Topić' in a description matches 'Topic'."""
    return unicodedata.normalize("NFKD", name).encode("ascii", "ignore").decode()


def parse_clock(s):
    m = CLOCK_RE.fullmatch(s or "")
    return int(m.group(1)) * 60 + float(m.group(2)) if m else 0.0


def list_games(season, date=None, limit=None):
    """Return [(game_id, final_scores_by_tricode)] for a season, oldest first."""
    df = leaguegamefinder.LeagueGameFinder(
        season_nullable=season,
        league_id_nullable="00",
        season_type_nullable="Regular Season",
        timeout=30,
    ).get_data_frames()[0]
    if date:
        df = df[df["GAME_DATE"] == date]
    games = {}
    for _, r in df.sort_values("GAME_DATE").iterrows():
        games.setdefault(r["GAME_ID"], {})[r["TEAM_ABBREVIATION"]] = int(r["PTS"])
    items = list(games.items())
    return items[:limit] if limit else items


def convert(game_id, df):
    """Convert a PlayByPlayV3 DataFrame into canonical event dicts."""
    home = next((t for t, loc in zip(df.teamTricode, df.location) if loc == "h" and t), "")
    away = next((t for t, loc in zip(df.teamTricode, df.location) if loc == "v" and t), "")
    if not home or not away:
        raise ValueError(f"{game_id}: could not determine home/away teams")

    # Assists only appear by name in the description: a last name, or an
    # initial plus last name ("L. James") when teammates share a last name.
    # Resolve them using everyone who appears for that team in this game;
    # names that still match two players are left unresolved.
    roster = {}
    for t, pid, name, name_i in zip(df.teamTricode, df.personId, df.playerName, df.playerNameI):
        if t and pid and name:
            for n in {name, name_i}:
                if n:
                    roster.setdefault((t, fold(n)), set()).add(str(pid))

    events = []
    home_score = away_score = 0
    for r in df.itertuples(index=False):
        new_home = int(r.scoreHome) if str(r.scoreHome).strip() else home_score
        new_away = int(r.scoreAway) if str(r.scoreAway).strip() else away_score
        delta = (new_home - home_score) + (new_away - away_score)

        action, desc = r.actionType, r.description or ""
        if action == "period":
            etype = "period_start" if r.subType == "start" else "period_end"
        elif action in SHOT_TYPES:
            etype = SHOT_TYPES[action]
        elif action == "Free Throw":
            etype = "free_throw_made" if delta > 0 else "free_throw_missed"
        elif action == "Foul" and "Technical" in (r.subType or ""):
            etype = "technical_foul"
        elif action in SIMPLE_TYPES:
            etype = SIMPLE_TYPES[action]
        elif action == "" and "STEAL" in desc:
            etype = "steal"
        elif action == "" and "BLOCK" in desc:
            etype = "block"
        else:
            etype = "other"

        ev = {
            "game_id": game_id,
            "event_num": len(events) + 1,  # source actionNumber isn't unique
            "home_team": home,
            "away_team": away,
            "period": int(r.period),
            "clock_secs": parse_clock(r.clock),
            "type": etype,
            "home_score": new_home,
            "away_score": new_away,
        }
        # Team-level rows (team rebounds, timeouts) have no tricode and put
        # the team id in personId, so derive the team from home/visitor.
        team = r.teamTricode or {"h": home, "v": away}.get(r.location, "")
        if team:
            ev["team"] = team
        if team and r.personId and r.playerName:  # no team: a referee (instant replay)
            ev["player_id"] = str(r.personId)
            ev["player_name"] = r.playerName
        if etype in ("shot_made", "free_throw_made") and delta > 0:
            ev["points"] = delta
        if etype in ("shot_made", "shot_missed") and int(r.shotValue or 0) in (2, 3):
            ev["shot_value"] = int(r.shotValue)
        if etype == "shot_made" and (m := ASSIST_RE.search(desc)):
            ev["assist_name"] = m.group(1)
            ids = roster.get((r.teamTricode, fold(m.group(1))), set())
            if len(ids) == 1:
                ev["assist_id"] = next(iter(ids))
        if desc:
            ev["description"] = desc

        events.append(ev)
        home_score, away_score = new_home, new_away
    return events


def resolve_assists_from_boxscore(game_id, events):
    """Fallback for assists the play-by-play can't resolve, e.g. teammates
    Stephen and Seth Curry ("St. Curry" / "Se. Curry"). The box score has first
    names, so match "<first-name prefix>. <last name>" against it."""
    unresolved = [ev for ev in events if "assist_name" in ev and "assist_id" not in ev]
    if not unresolved:
        return
    box = boxscoretraditionalv3.BoxScoreTraditionalV3(game_id=game_id, timeout=30).get_data_frames()[0]
    roster = [(t, fold(f), fold(l), str(pid)) for t, f, l, pid in
              zip(box.teamTricode, box.firstName, box.familyName, box.personId)]
    for ev in unresolved:
        prefix, _, last = fold(ev["assist_name"]).rpartition(". ")
        if not last:
            prefix, last = "", fold(ev["assist_name"])
        ids = {pid for t, f, l, pid in roster
               if t == ev["team"] and l == last and f.startswith(prefix)}
        if len(ids) == 1:
            ev["assist_id"] = ids.pop()


def fetch_game(game_id, out_dir, expected=None):
    df = playbyplayv3.PlayByPlayV3(game_id=game_id, timeout=30).get_data_frames()[0]
    events = convert(game_id, df)
    resolve_assists_from_boxscore(game_id, events)
    last = events[-1]

    if expected:
        got = {last["home_team"]: last["home_score"], last["away_team"]: last["away_score"]}
        if got != expected:
            print(f"  WARNING {game_id}: final score {got} != box score {expected}", file=sys.stderr)

    path = out_dir / f"{game_id}.jsonl"
    with path.open("w") as f:
        for ev in events:
            f.write(json.dumps(ev) + "\n")
    print(f"{game_id}: {last['away_team']} {last['away_score']} @ "
          f"{last['home_team']} {last['home_score']}  ({len(events)} events) -> {path}")


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--season", default="2025-26", help="e.g. 2025-26")
    p.add_argument("--date", help="only games on this date, YYYY-MM-DD")
    p.add_argument("--limit", type=int, help="max number of games")
    p.add_argument("--game-id", action="append", help="specific game id (repeatable)")
    p.add_argument("--out", default="data/games", help="output directory")
    p.add_argument("--delay", type=float, default=1.0, help="seconds between requests (be polite)")
    args = p.parse_args()

    out_dir = Path(args.out)
    out_dir.mkdir(parents=True, exist_ok=True)

    games = [(g, None) for g in args.game_id] if args.game_id else list_games(args.season, args.date, args.limit)
    if not games:
        sys.exit("no games found")

    failures = 0
    for i, (game_id, expected) in enumerate(games):
        if i:
            time.sleep(args.delay)
        try:
            fetch_game(game_id, out_dir, expected)
        except Exception as e:  # keep going; one bad game shouldn't stop a batch
            failures += 1
            print(f"{game_id}: FAILED: {e}", file=sys.stderr)
    if failures:
        sys.exit(f"{failures} of {len(games)} games failed")


if __name__ == "__main__":
    main()
