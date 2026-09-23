import { Client } from "pg";

export function badHelper(): typeof Client {
  return Client;
}
