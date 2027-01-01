"""Compare two successful single-pass TestF2Capacity runs at equal offered load."""

import argparse
from pathlib import Path


def measurements(path):
    results = {}
    with path.open(encoding="utf-8") as lines:
        for line in lines:
            _, marker, sample = line.partition("F2_CAPACITY ")
            if not marker:
                continue
            fields = dict(item.split("=", 1) for item in sample.split())
            delay, workers = int(fields["rtt_ms"]), int(fields["workers"])
            key = delay, workers
            attempts, reads = int(fields["attempts"]), int(fields["reads"])
            rejected = int(fields["http429"])
            if (
                key in results
                or attempts != 8 * workers
                or float(fields["seconds"]) != 8 * (delay + 600) / 1000
                or not 0 < reads <= attempts
                or (workers == 12 and reads != attempts)
                or reads + rejected != attempts
                or any(int(fields[k]) for k in ("http503", "other_errors", "unfinished"))
            ):
                raise ValueError
            results[key] = reads
    if results.keys() != {(400, 12), (400, 48), (2400, 12), (2400, 48)}:
        raise ValueError
    return results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    args = parser.parse_args()
    try:
        before, after = measurements(args.before), measurements(args.after)
    except (OSError, KeyError, ValueError):
        parser.error("Mesures incomplètes, incompatibles ou erronées.")
    for (delay, workers), old in sorted(before.items()):
        new = after[delay, workers]
        print(f"{delay} ms · {workers} lecteurs · {old} → {new} lectures · ×{new / old:.2f}")
        if new != 8 * workers or new < old * (2 if workers == 48 else 1):
            parser.error("Objectif de débit utile manqué.")


if __name__ == "__main__":
    main()
