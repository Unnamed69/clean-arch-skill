const DB = process.env.DB;

export function handler(): unknown {
  return Container.get(app.locals.token);
}

void DB;
