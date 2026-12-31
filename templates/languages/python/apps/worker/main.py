import json
import sys


def process(line: str) -> str:
    return json.dumps(json.loads(line), ensure_ascii=False, separators=(",", ":"))


if __name__ == "__main__":
    for message in sys.stdin:
        print(process(message), flush=True)
