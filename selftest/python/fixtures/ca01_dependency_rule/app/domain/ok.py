from app.use_cases.ok import OkDto  # CA-01 violation: domain may not import use_cases (outward)


class BadEntityWithOutwardImport:
    def __init__(self, dto: OkDto) -> None:
        self.dto = dto
