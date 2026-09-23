export class BadHandler {
  register(app: { locals: Record<string, unknown> }): void {
    app.locals.thing = "x";
  }
}
