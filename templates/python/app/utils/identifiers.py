"""Ring 0: stdlib-only, generic, one category per file (CA-03).

Free functions are legal HERE ONLY (CA-06's one exemption besides constructors and the entry
point) — nothing below is a class because nothing here holds state or needs a collaborator.
"""

from __future__ import annotations

import uuid


def new_id() -> str:
    """A fresh opaque identifier. No entropy source is injected: this is a pure stdlib call,
    not a collaborator — a component that needs a REPLACEABLE id source takes one as a
    constructor parameter instead of calling this directly (CA-05's value-vs-collaborator line).

    Example:
        >>> new_id()  # doctest: +SKIP
        '0c7d2f4e9b1a4c3d8e6f5a2b1c0d9e8f'
        >>> len(new_id())
        32
    """
    return uuid.uuid4().hex
