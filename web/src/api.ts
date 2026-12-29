// Made from internal/api by "go test ./internal/api -update". Do not edit.

export interface Problem {
  code: string;
  values?: Record<string, string>;
  line?: number;
}

export interface Failure {
  problems: Problem[];
  pause?: number;
}

export interface Commands {
  code: string;
  resetCode: string;
  resetPassword: string;
}

export interface Session {
  stage: "new" | "login" | "app" | "in";
  needsCode: boolean;
  language: string;
  clock: number;
  demo: boolean;
  version: string;
  commands: Commands;
}

export interface SetPassword {
  code: string;
  password: string;
  language: string;
}

export interface QR {
  size: number;
  path: string;
}

export interface AppSetup {
  secret: string;
  qr: QR;
}

export interface Code {
  code: string;
}

export interface Login {
  password: string;
  code: string;
}

export interface Entry {
  id: string;
  protocol: string;
  port: number;
  fields: Record<string, string>;
}

export interface Change {
  action: "+" | "-" | "~";
  kind: "program" | "settings" | "keys" | "lists" | "entry" | "route" | "profile";
  name: string;
  port: number;
  details: Problem[];
}

export interface Plan {
  id: string;
  changes: Change[];
  restarts: boolean;
  cut: number;
  first: boolean;
}

export interface Look {
  at: number;
  state: "works" | "stopped" | "empty" | "unreachable";
  os: string;
  arch: string;
  xray: string;
  tested: boolean;
  bbr: boolean;
  plan: Plan | null;
  problems: Problem[];
  advice: Problem[];
}

export interface Job {
  kind: "apply" | "remove";
  state: "running" | "done" | "failed";
  step: "" | "connect" | "programs" | "apply" | "look";
  problems: Problem[];
  started: number;
  ended: number;
}

export interface Server {
  id: string;
  name: string;
  address: string;
  ssh: string;
  entries: Entry[];
  look: Look | null;
  job: Job | null;
}

export interface Group {
  id: string;
  name: string;
}

export interface Profile {
  id: string;
  name: string;
  group: string;
  until: string;
  ended: boolean;
  off: boolean;
  servers: string[];
  used: boolean;
  phonesGiven: number[];
}

export interface Field {
  type: "text" | "site" | "number" | "flag" | "choice";
  options: string[];
  default: string;
  advanced: boolean;
}

export interface Protocol {
  id: string;
  title: string;
  network: string;
  port: number;
  phones: number;
  apps: string[];
  fields: Record<string, Field>;
  tellsList: boolean;
}

export interface State {
  problems: Problem[];
  servers: Server[];
  groups: Group[];
  profiles: Profile[];
  protocols: Protocol[];
  allow: string;
}

export interface NewEntry {
  protocol: string;
  port: number;
  fields: Record<string, string>;
}

export interface NewServer {
  name: string;
  address: string;
  ssh: string;
  key: string;
  entries: NewEntry[];
  route: string;
  group: string;
}

export interface Key {
  key: string;
}

export interface Offer {
  os: string;
  arch: string;
  tested: boolean;
  site: string;
  ports: Record<string, number[]>;
}

export interface ID {
  id: string;
}

export interface ServerEdit {
  name?: string;
  address?: string;
  ssh?: string;
  key?: string;
}

export interface Apply {
  plan: string;
}

export interface Improve {
  advice: string;
}

export interface RemoveServer {
  code: string;
  gone: boolean;
}

export interface NewProfile {
  name: string;
  group: string;
  until: string;
}

export interface Access {
  id: string;
  problems: Problem[];
}

export interface ProfileEdit {
  name?: string;
  until?: string;
  off?: boolean;
}

export interface Store {
  system: "android" | "iphone";
  app: string;
  url: string;
  qr: QR | null;
}

export interface Link {
  title: string;
  protocol: string;
  text: string;
  qr: QR | null;
  file: string;
  stores: Store[];
}

export interface Phone {
  file: string;
  phone: number;
}

export interface PhoneFile {
  name: string;
  text: string;
  qr: QR | null;
}

export interface Arrived {
  used: boolean;
}

export interface Browser {
  id: number;
  device: string;
  created: number;
  seen: number;
  here: boolean;
}

export interface Settings {
  sessions: Browser[];
  spareCodes: number;
}

export interface NewPassword {
  current: string;
  password: string;
  code: string;
}

export interface SpareCodes {
  codes: string[];
}

export interface Language {
  language: string;
}

export interface SessionID {
  id: number;
}

export interface Event {
  id: number;
  at: number;
  code: string;
  values: Record<string, string>;
}

/** What every call takes and gives. */
export interface Calls {
  "GET /session": { in: null; out: Session };
  "POST /setup/password": { in: SetPassword; out: Session };
  "GET /setup/app": { in: null; out: AppSetup };
  "POST /setup/app": { in: Code; out: Session };
  "POST /login": { in: Login; out: Session };
  "POST /logout": { in: null; out: null };
  "GET /state": { in: null; out: State };
  "POST /servers/meet": { in: NewServer; out: Key };
  "POST /servers/inspect": { in: NewServer; out: Offer };
  "POST /servers": { in: NewServer; out: ID };
  "PATCH /servers/{id}": { in: ServerEdit; out: null };
  "GET /servers/{id}/look": { in: null; out: Look };
  "GET /servers/{id}/offer": { in: null; out: Offer };
  "POST /servers/{id}/apply": { in: Apply; out: null };
  "POST /servers/{id}/improve": { in: Improve; out: null };
  "POST /servers/{id}/remove": { in: RemoveServer; out: null };
  "POST /servers/{id}/entries": { in: NewEntry; out: null };
  "PATCH /servers/{id}/entries/{entry}": { in: NewEntry; out: null };
  "DELETE /servers/{id}/entries/{entry}": { in: null; out: null };
  "POST /profiles": { in: NewProfile; out: Access };
  "PATCH /profiles/{id}": { in: ProfileEdit; out: Access };
  "DELETE /profiles/{id}": { in: null; out: Access };
  "POST /profiles/{id}/replace": { in: null; out: Access };
  "GET /profiles/{id}/links": { in: null; out: Link[] };
  "POST /profiles/{id}/phones": { in: Phone; out: PhoneFile };
  "GET /profiles/{id}/arrived": { in: null; out: Arrived };
  "GET /settings": { in: null; out: Settings };
  "POST /settings/password": { in: NewPassword; out: null };
  "POST /settings/spare-codes": { in: Code; out: SpareCodes };
  "POST /settings/language": { in: Language; out: null };
  "POST /settings/log-out": { in: SessionID; out: null };
  "GET /journal": { in: null; out: Event[] };
}
