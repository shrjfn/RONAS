import { createClient } from "@libsql/client";
import fs from "node:fs";
const env = Object.fromEntries(fs.readFileSync(".env.local","utf8").split("\n")
  .filter(l=>l.includes("=")&&!l.trim().startsWith("#"))
  .map(l=>[l.slice(0,l.indexOf("=")).trim(), l.slice(l.indexOf("=")+1).trim().replace(/^["']|["']$/g,"")]));
const remote = createClient({ url: env.TURSO_DATABASE_URL, authToken: env.TURSO_AUTH_TOKEN });
const local = createClient({ url: "file:roshan.db" });
const tbls = async (c) => (await c.execute(`select name from sqlite_master where type='table' and name not like 'sqlite_%' and name not like '__drizzle%' order by name`)).rows.map(r=>r.name);
const [lt, rt] = [await tbls(local), await tbls(remote)];
console.log("TABLES missing on remote:", lt.filter(t=>!rt.includes(t)).join(", ")||"(none)");
console.log("TABLES only on remote:", rt.filter(t=>!lt.includes(t)).join(", ")||"(none)");
for (const t of lt.filter(t=>rt.includes(t))) {
  const cols = async (c) => (await c.execute(`PRAGMA table_info(${t})`)).rows;
  const [lc, rc] = [await cols(local), await cols(remote)];
  const rn = rc.map(r=>r.name);
  const missing = lc.filter(r=>!rn.includes(r.name));
  const extra = rc.filter(r=>!lc.map(x=>x.name).includes(r.name));
  if (missing.length || extra.length)
    console.log(`  ${t}: MISSING_ON_REMOTE=[${missing.map(m=>`${m.name} ${m.type}${m.notnull?" NOT NULL":""}${m.dflt_value!=null?" DEFAULT "+m.dflt_value:""}`).join(" | ")}] EXTRA_ON_REMOTE=[${extra.map(e=>e.name).join(",")}]`);
}
