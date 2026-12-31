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
  stage: "new" | "login" | "in";
  needsCode: boolean;
  byProxy: boolean;
  proof: "" | "code" | "password";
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

export interface Login {
  password: string;
  code: string;
}

export interface Check {
  at: number;
  state: "works" | "silent" | "freezes" | "unknown" | "old";
  milliseconds: number;
  noHttp3: boolean;
}

export interface Entry {
  id: string;
  protocol: string;
  port: number;
  fields: Record<string, string>;
  links: boolean;
  fine: string;
  check: Check | null;
}

export interface Exit {
  id: string;
  name: string;
  type: "socks" | "http" | "address";
  address: string;
  hasLogin: boolean;
}

export interface Change {
  action: "+" | "-" | "~";
  kind: "program" | "settings" | "keys" | "lists" | "entry" | "route" | "link" | "profile" | "server" | "exit" | "filter" | "rules" | "group";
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

export interface JobStep {
  code: string;
  values: Record<string, string>;
  started: number;
  ended: number;
  isTrouble: boolean;
}

export interface Job {
  kind: "apply" | "remove";
  state: "queued" | "running" | "done" | "failed";
  steps: JobStep[];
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
  exits: Exit[];
  fine: string;
  look: Look | null;
  job: Job | null;
}

export interface Filter {
  id: string;
  name: string;
  lines: string[];
  url: string;
  file: string;
  long: number;
}

export interface Target {
  block: boolean;
  leave: string;
  exit: string;
}

export interface Rule {
  set: string;
  filter: string;
  target: Target;
}

export interface RuleSet {
  id: string;
  name: string;
  rules: Rule[];
}

export interface Route {
  id: string;
  name: string;
  off: boolean;
  places: string[][];
  rules: Rule[];
  rest: Target;
}

export interface Group {
  id: string;
  name: string;
  off: boolean;
  routes: string[];
  until: string;
  traffic: string;
  limit: number;
  used: number;
}

export interface Taken {
  phone: number;
  page: boolean;
  at: number;
  fresh: boolean;
}

export interface Profile {
  id: string;
  name: string;
  group: string;
  routes: string[];
  ownRoutes: boolean;
  until: string;
  ownUntil: boolean;
  traffic: string;
  limit: number;
  used: number;
  spent: boolean;
  ended: boolean;
  off: boolean;
  servers: string[];
  connected: boolean;
  phonesGiven: number[];
  page: string;
  taken: Taken[];
}

export interface Field {
  type: "text" | "site" | "domain" | "number" | "flag" | "choice";
  options: string[];
  default: string;
  advanced: boolean;
}

export interface Protocol {
  id: string;
  title: string;
  network: string;
  also: string;
  alsoField: string;
  port: number;
  names: string[];
  phones: number;
  apps: string[];
  fields: Record<string, Field>;
  links: boolean;
  tellsList: boolean;
}

export interface Waiting {
  server: string;
  changes: Change[];
  cut: number;
}

export interface State {
  problems: Problem[];
  servers: Server[];
  filters: Filter[];
  ruleSets: RuleSet[];
  routes: Route[];
  groups: Group[];
  profiles: Profile[];
  protocols: Protocol[];
  allow: string;
  waiting: Waiting[];
  mark: string;
  canUndo: boolean;
  backup: number;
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
  sites: string[];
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
  fine?: string;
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

export interface EntryEdit {
  port?: number;
  fields?: Record<string, string>;
  fine?: string;
  links?: boolean;
}

export interface Proxy {
  user: string;
  password: string;
}

export interface ExitEdit {
  name?: string;
  type?: string;
  address?: string;
  login?: Proxy;
}

export interface Mark {
  mark: string;
}

export interface Version {
  id: string;
  at: number;
  changes: Change[];
}

export interface RouteEdit {
  name?: string;
  off?: boolean;
  places?: string[][];
  rules?: Rule[];
  rest?: Target;
  groups?: string[];
}

export interface Found {
  set: string;
  filter: string;
  line: string;
  target: Target;
  from: string;
  next: string[][];
  exit: string;
  block: boolean;
}

export interface FilterEdit {
  name?: string;
  lines?: string[];
  url?: string;
}

export interface FineFields {
  server: string[];
  entry: string[];
}

export interface RuleSetEdit {
  name?: string;
  rules?: Rule[];
}

export interface TrafficRow {
  at: number;
  server: string;
  profile: string;
  route: string;
  link: string;
  bytes: number;
}

export interface Traffic {
  piece: number;
  from: number;
  rows: TrafficRow[];
}

export interface GroupEdit {
  name?: string;
  off?: boolean;
  routes?: string[];
  until?: string;
  traffic?: string;
}

export interface Access {
  id: string;
  problems: Problem[];
}

export interface RemoveGroup {
  to: string;
}

export interface NewProfile {
  name: string;
  group: string;
  until: string;
  traffic: string;
}

export interface ProfileEdit {
  name?: string;
  until?: string;
  off?: boolean;
  traffic?: string;
  group?: string;
  routes?: string[];
}

export interface QR {
  size: number;
  path: string;
}

export interface Store {
  system: "android" | "iphone";
  app: string;
  url: string;
  qr: QR | null;
}

export interface Link {
  title: string;
  route: string;
  server: string;
  port: number;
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

export interface Backup {
  name: string;
  at: number;
  size: number;
}

export interface Backups {
  hasPassword: boolean;
  list: Backup[];
}

export interface Settings {
  sessions: Browser[];
  spareCodes: number;
  telegram: string;
  webhook: string;
  notices: string[];
  backups: Backups;
}

export interface NewPassword {
  current: string;
  password: string;
  code: string;
}

export interface AppSetup {
  secret: string;
  qr: QR;
}

export interface Code {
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

export interface ProgramKey {
  id: number;
  name: string;
  level: "look" | "access" | "all";
  group: string;
  until: string;
  created: number;
  seen: number;
}

export interface NewKey {
  name: string;
  level: "look" | "access" | "all";
  group: string;
  until: string;
  code: string;
}

export interface Secret {
  secret: string;
}

export interface Token {
  token: string;
}

export interface Webhook {
  url: string;
}

export interface Notices {
  notices: string[];
}

export interface BackupPassword {
  password: string;
  code: string;
}

export interface TakeBackup {
  name: string;
  code: string;
}

export interface File {
  name: string;
  data: string;
}

export interface Restore {
  code: string;
  password: string;
  data: string;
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
  "POST /servers/{id}/check": { in: null; out: null };
  "POST /servers/{id}/improve": { in: Improve; out: null };
  "POST /servers/{id}/remove": { in: RemoveServer; out: null };
  "POST /servers/{id}/entries": { in: NewEntry; out: null };
  "PATCH /servers/{id}/entries/{entry}": { in: EntryEdit; out: null };
  "DELETE /servers/{id}/entries/{entry}": { in: null; out: null };
  "POST /servers/{id}/exits": { in: ExitEdit; out: ID };
  "PATCH /servers/{id}/exits/{entry}": { in: ExitEdit; out: ID };
  "DELETE /servers/{id}/exits/{entry}": { in: null; out: null };
  "POST /apply": { in: Mark; out: null };
  "GET /versions": { in: null; out: Version[] };
  "POST /versions/back": { in: ID; out: null };
  "POST /routes": { in: RouteEdit; out: ID };
  "PATCH /routes/{id}": { in: RouteEdit; out: null };
  "DELETE /routes/{id}": { in: null; out: null };
  "GET /routes/{id}/where": { in: null; out: Found };
  "POST /filters": { in: FilterEdit; out: ID };
  "PATCH /filters/{id}": { in: FilterEdit; out: null };
  "DELETE /filters/{id}": { in: null; out: null };
  "GET /fine-fields": { in: null; out: FineFields };
  "GET /ready-lists": { in: null; out: string[] };
  "POST /rule-sets": { in: RuleSetEdit; out: ID };
  "PATCH /rule-sets/{id}": { in: RuleSetEdit; out: null };
  "DELETE /rule-sets/{id}": { in: null; out: null };
  "GET /traffic": { in: null; out: Traffic };
  "POST /groups": { in: GroupEdit; out: ID };
  "PATCH /groups/{id}": { in: GroupEdit; out: Access };
  "POST /groups/{id}/remove": { in: RemoveGroup; out: Access };
  "POST /profiles": { in: NewProfile; out: Access };
  "PATCH /profiles/{id}": { in: ProfileEdit; out: Access };
  "DELETE /profiles/{id}": { in: null; out: Access };
  "POST /profiles/{id}/replace": { in: null; out: Access };
  "GET /profiles/{id}/links": { in: null; out: Link[] };
  "GET /profiles/{id}/page": { in: null; out: QR };
  "POST /profiles/{id}/phones": { in: Phone; out: PhoneFile };
  "GET /profiles/{id}/arrived": { in: null; out: Arrived };
  "GET /settings": { in: null; out: Settings };
  "POST /settings/password": { in: NewPassword; out: null };
  "GET /settings/app": { in: null; out: AppSetup };
  "POST /settings/app": { in: Code; out: Session };
  "POST /settings/app/off": { in: Code; out: Session };
  "POST /settings/spare-codes": { in: Code; out: SpareCodes };
  "POST /settings/language": { in: Language; out: null };
  "POST /settings/log-out": { in: SessionID; out: null };
  "GET /keys": { in: null; out: ProgramKey[] };
  "POST /keys": { in: NewKey; out: Secret };
  "POST /keys/delete": { in: SessionID; out: null };
  "POST /settings/telegram": { in: Token; out: null };
  "POST /settings/webhook": { in: Webhook; out: Secret };
  "POST /settings/notices": { in: Notices; out: null };
  "POST /settings/test": { in: null; out: null };
  "POST /settings/backup-password": { in: BackupPassword; out: null };
  "POST /settings/backup": { in: null; out: null };
  "POST /settings/take-backup": { in: TakeBackup; out: File };
  "POST /setup/restore": { in: Restore; out: null };
  "GET /journal": { in: null; out: Event[] };
}
