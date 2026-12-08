"""Selects the bundled puzzles from the Lichess puzzle database.

Usage:
    zstd -dc lichess_db_puzzle.csv.zst | python3 -I tools/make_puzzles.py data ui/Themes.js

Reads the CSV on standard input (PuzzleId, FEN, Moves, Rating,
RatingDeviation, Popularity, NbPlays, Themes, GameUrl, OpeningTags) and
writes one shard per 100 rating points, data/r06.txt to data/r25.txt,
plus ui/Themes.js (theme codes, French labels, counts per shard).

A shard line is `id|fen|moves|rating|codes`: the FEN without its move
counters, the UCI moves (the first one is the opponent's), and one letter
per known theme. Every shard holds at most BAND_SIZE puzzles, so a puzzle's
global index is band * BAND_SIZE + line.
"""
import csv
import json
import random
import sys
from pathlib import Path

LOW, HIGH = 600, 2600
BAND_SIZE = 2500
# Puzzles reserved per pickable theme in each shard, before the rest is
# filled at random.
THEME_QUOTA = 70
RESERVOIR = 600
GENERAL_RESERVOIR = 8000

# (Lichess key, French label, pickable in the "Thème" mode). The letter
# code of a theme is its position in this list.
THEMES = [
    ("mateIn1", "Mat en 1", True),
    ("mateIn2", "Mat en 2", True),
    ("mateIn3", "Mat en 3", True),
    ("fork", "Fourchette", True),
    ("pin", "Clouage", True),
    ("skewer", "Enfilade", True),
    ("discoveredAttack", "Attaque à la découverte", True),
    ("doubleCheck", "Échec double", True),
    ("sacrifice", "Sacrifice", True),
    ("deflection", "Déviation", True),
    ("attraction", "Attraction", True),
    ("backRankMate", "Mat du couloir", True),
    ("hangingPiece", "Pièce en prise", True),
    ("trappedPiece", "Pièce piégée", True),
    ("capturingDefender", "Élimination du défenseur", True),
    ("quietMove", "Coup tranquille", True),
    ("defensiveMove", "Coup défensif", True),
    ("intermezzo", "Coup intermédiaire", True),
    ("clearance", "Dégagement", True),
    ("interference", "Interférence", True),
    ("xRayAttack", "Rayon X", True),
    ("promotion", "Promotion", True),
    ("endgame", "Finale", True),
    ("rookEndgame", "Finale de tours", True),
    ("pawnEndgame", "Finale de pions", True),
    ("zugzwang", "Zugzwang", True),
    ("exposedKing", "Roi exposé", True),
    ("smotheredMate", "Mat à l'étouffée", False),
    ("mateIn4", "Mat en 4", False),
    ("mateIn5", "Mat en 5 ou plus", False),
    ("mate", "Mat", False),
    ("kingsideAttack", "Attaque à l'aile roi", False),
    ("queensideAttack", "Attaque à l'aile dame", False),
    ("advancedPawn", "Pion avancé", False),
    ("underPromotion", "Sous-promotion", False),
    ("enPassant", "Prise en passant", False),
    ("castling", "Roque", False),
    ("queenEndgame", "Finale de dames", False),
    ("bishopEndgame", "Finale de fous", False),
    ("knightEndgame", "Finale de cavaliers", False),
    ("queenRookEndgame", "Finale dame et tour", False),
    ("opening", "Ouverture", False),
    ("middlegame", "Milieu de partie", False),
    ("crushing", "Avantage décisif", False),
    ("advantage", "Avantage", False),
    ("equality", "Égalisation", False),
    ("oneMove", "Un coup", False),
    ("short", "Courte", False),
    ("long", "Longue", False),
    ("veryLong", "Très longue", False),
    ("anastasiaMate", "Mat d'Anastasia", False),
    ("arabianMate", "Mat arabe", False),
    ("hookMate", "Mat du crochet", False),
    ("dovetailMate", "Mat de la queue d'aronde", False),
    ("bodenMate", "Mat de Boden", False),
    ("doubleBishopMate", "Mat des deux fous", False),
]
ALPHABET = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
CODE = {key: ALPHABET[i] for i, (key, _, _) in enumerate(THEMES)}
PICKABLE = [key for key, _, pick in THEMES if pick]


def good(row):
    rating = int(row["Rating"])
    if not LOW <= rating < HIGH:
        return False
    if int(row["RatingDeviation"]) > 90 or int(row["Popularity"]) < 85:
        return False
    # Harder puzzles are played less; ask fewer plays of them.
    return int(row["NbPlays"]) >= (600 if rating < 2000 else 250)


def compact(row):
    fen = " ".join(row["FEN"].split()[:4])
    codes = "".join(CODE[t] for t in row["Themes"].split() if t in CODE)
    return (row["PuzzleId"], fen, row["Moves"], int(row["Rating"]), codes)


class Reservoir:
    def __init__(self, size, rng):
        self.size, self.rng, self.items, self.seen = size, rng, [], 0

    def add(self, item):
        self.seen += 1
        if len(self.items) < self.size:
            self.items.append(item)
        else:
            j = self.rng.randrange(self.seen)
            if j < self.size:
                self.items[j] = item


def main():
    out_dir, themes_js = Path(sys.argv[1]), Path(sys.argv[2])
    rng = random.Random(20261204)
    bands = range(LOW // 100, HIGH // 100)
    by_theme = {b: {t: Reservoir(RESERVOIR, rng) for t in PICKABLE} for b in bands}
    general = {b: Reservoir(GENERAL_RESERVOIR, rng) for b in bands}
    total = kept = 0
    for row in csv.DictReader(sys.stdin):
        total += 1
        if not good(row):
            continue
        kept += 1
        item = compact(row)
        band = item[3] // 100
        general[band].add(item)
        tags = set(row["Themes"].split())
        for t in PICKABLE:
            if t in tags:
                by_theme[band][t].add(item)

    out_dir.mkdir(parents=True, exist_ok=True)
    counts = {t: [] for t, _, _ in THEMES}
    summary = []
    for band in bands:
        chosen, ids = [], set()
        # Rarest themes first, so that common ones do not use up their slots.
        for t in sorted(PICKABLE, key=lambda t: len(by_theme[band][t].items)):
            pool = sorted(by_theme[band][t].items)
            rng.shuffle(pool)
            n = 0
            for item in pool:
                if n >= THEME_QUOTA:
                    break
                if item[0] not in ids:
                    chosen.append(item)
                    ids.add(item[0])
                n += 1
        pool = sorted(general[band].items)
        rng.shuffle(pool)
        for item in pool:
            if len(chosen) >= BAND_SIZE:
                break
            if item[0] not in ids:
                chosen.append(item)
                ids.add(item[0])
        chosen.sort(key=lambda it: (it[3], it[0]))
        with open(out_dir / f"r{band:02d}.txt", "w", encoding="utf-8") as f:
            for pid, fen, moves, rating, codes in chosen:
                f.write(f"{pid}|{fen}|{moves}|{rating}|{codes}\n")
        for t, _, _ in THEMES:
            counts[t].append(sum(1 for it in chosen if CODE[t] in it[4]))
        summary.append((band, len(chosen)))

    themes = [{"key": k, "code": CODE[k], "label": label, "pick": pick, "counts": counts[k]}
              for k, label, pick in THEMES]
    with open(themes_js, "w", encoding="utf-8") as f:
        f.write(".pragma library\n\n")
        f.write("// Generated by tools/make_puzzles.py from the Lichess puzzle database (CC0).\n")
        f.write(f"// Shards r{LOW // 100:02d} to r{HIGH // 100 - 1:02d}, {BAND_SIZE} puzzles at most each.\n\n")
        f.write(f"var FIRST_BAND = {LOW // 100};\n")
        f.write(f"var LAST_BAND = {HIGH // 100 - 1};\n")
        f.write(f"var BAND_SIZE = {BAND_SIZE};\n")
        f.write(f"var bandCounts = {json.dumps([n for _, n in summary])};\n")
        f.write("var list = " + json.dumps(themes, ensure_ascii=False, separators=(",", ":")) + ";\n")
    print(f"read {total}, kept {kept} candidates", file=sys.stderr)
    for band, n in summary:
        low = {t: counts[t][band - LOW // 100] for t in PICKABLE if counts[t][band - LOW // 100] < 40}
        print(f"r{band:02d}: {n} {low}", file=sys.stderr)


main()
