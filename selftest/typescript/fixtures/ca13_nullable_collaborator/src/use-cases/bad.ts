export interface Helper {
  ping(): void;
}

export class BadService {
  constructor(private readonly helper?: Helper) {}
}
