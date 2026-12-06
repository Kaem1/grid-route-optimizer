"""Canonical optimizer names and compatibility with recorded identifiers."""

DISJOINT = "disjoint"
OVERLAP = "overlap"
HYBRID = "hybrid"

_LEGACY_NAMES = {
    "ls-mcpp": DISJOINT,
    "ls-mcpp-overlap-pure": OVERLAP,
    "ls-mcpp-overlap": HYBRID,
}


def normalize_algorithm(name):
    return _LEGACY_NAMES.get(name, name)
