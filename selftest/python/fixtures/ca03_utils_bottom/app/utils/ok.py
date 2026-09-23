import requests  # CA-03 violation: utils may only import stdlib


def helper(x: int) -> int:
    return x + 1
