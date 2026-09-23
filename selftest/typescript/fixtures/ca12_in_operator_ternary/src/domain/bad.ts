export interface Port {
  [key: string]: unknown;
}

export class BadReader {
  port: Port;

  constructor(port: Port) {
    this.port = port;
  }

  read(): unknown {
    // `in`-check-and-ternary reflective read (CA-12 shape) instead of a named port member.
    return "legacyMode" in this.port ? this.port["legacyMode"] : "unknown";
  }
}
