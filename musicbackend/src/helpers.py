import re

_VIEW_RE = re.compile(r"([\d.]+)\s*([KMB]?)", re.IGNORECASE)


def parse_views(views_str: str | None) -> int:
    if not views_str:
        return 0
    m = _VIEW_RE.search(views_str.replace(",", ""))
    if not m:
        return 0
    num = float(m.group(1))
    mult = {"": 1, "K": 1_000, "M": 1_000_000, "B": 1_000_000_000}[m.group(2).upper()]
    return int(num * mult)


def clean_string(text: str) -> str:
    if not text:
        return ""
    return re.sub(r"[^a-zA-Z0-9]", "", text).lower()