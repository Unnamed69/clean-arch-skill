from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkDto:
    value: int


class TokenScanner:
    """CA-17 positive control: a synchronous infinite-form loop with its own `break` and no wait
    is a parse loop, not a daemon, and stays legal (rules.md CA-17 Tripwire)."""

    def __init__(self) -> None:
        pass

    def first_gap(self, tokens: list[str]) -> int:
        """
        Example:
            >>> token_scanner = TokenScanner()
            >>> token_scanner.first_gap(["dau", "wau", "", "mau"])
            2
        """
        i = 0
        while True:
            if i >= len(tokens) or tokens[i] == "":
                break
            i += 1
        return i
