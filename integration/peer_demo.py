"""Interactive origin fixture for a real two-device test. Only listens on loopback."""
import argparse
import re
from uuid import uuid4

from peer_lab import MIB, Feed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", default="Coast-" + uuid4().hex[:6], help="Unique base filename for this run")
    args = parser.parse_args()
    if not re.fullmatch("[a-zA-Z0-9_-]{1,42}", args.name):
        parser.error("use a short name with letters, numbers, hyphens or underscores")
    source = Feed(size=24 * MIB, delay=0.009)
    try:
        source.limit = 8 * MIB
        print("Paste into GoSync on THIS device", source.url(args.name), flush=True)
        print("Expected SHA-256", source.digest(), flush=True)
        for limit in (16, 24):
            input(f"Hold at {limit - 8} MiB. Press Enter to release up to {limit} MiB. ")
            source.limit = limit * MIB
            print("Upstream GETs so far", sum(source.hits.values()), flush=True)
        input("Once both copies are verified, press Enter to close the fixture. ")
        hits = sum(source.hits.values())
        print("Total upstream GETs", hits)
        if hits != 1:
            raise SystemExit("Expected exactly one request for the uninterrupted run")
    finally:
        source.close()


if __name__ == "__main__":
    main()
