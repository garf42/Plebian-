// Every string the app itself shows or speaks. Labels, names, times, counts
// and statuses only: no hints, captions, instructions or empty-state
// sentences (PL-01). Written as they read; LAB, STAMP and TITLE uppercase
// them by construction. test/app/test_no_explanatory_strings_test.dart checks
// [S.all] and that no screen carries a string literal of its own.
abstract final class S {
  static const plebian = 'Plebian';
  static const wordmark = 'plebian';
  static const menu = 'Menu';
  static const chat = 'Chat';
  static const journal = 'Journal';
  static const tasks = 'Tasks';
  static const omi = 'Omi';
  static const settings = 'Settings';
  static const openTasks = 'Open tasks';
  static const back = 'Back';
  static const open = 'Open';
  static const close = 'Close';

  static const live = 'live';
  static const syncing = 'syncing';
  static const outOfRange = 'out of range';
  static const charging = 'charging';
  static const unreachable = 'unreachable';
  static const queued = 'queued';
  static const refused = 'refused';

  static const days = 'Days';
  static const taps = 'Taps';
  static const showDays = 'Show days';
  static const showTaps = 'Show taps';
  static const search = 'Search';
  static const searchPh = 'search';
  static const heard = 'heard';
  static const heardTitle = 'Heard';
  static const said = 'said';
  static const tap = 'tap';
  static const tapped = 'tapped';
  static const tapsCount = 'taps';
  static const messages = 'messages';
  static const you = 'you';
  static const viaOmi = 'Omi';
  static const viaApp = 'app';

  static const message = 'Message';
  static const messagePh = 'message';
  static const send = 'Send';
  static const removeQuote = 'Remove quote';
  static const discuss = 'Discuss';
  static const answer = 'Answer';

  // Status words and tags (conventions: Voice).
  static const pending = 'Pending';
  static const approved = 'Approved';
  static const denied = 'Denied';
  static const placed = 'Placed';
  static const dropped = 'Dropped';
  static const failed = 'Failed';
  static const question = 'Question';
  static const draft = 'Draft';
  static const kept = 'Kept';
  static const breakage = 'Breakage';
  static const security = 'Security';
  static const idea = 'Idea';
  static const replay = 'Replay';
  static const asDrafted = 'as drafted';
  static const changed = 'changed';
  static const turnedDown = 'turned down';

  static const play = 'Play';
  static const pause = 'Pause';
  static const note = 'Note';
  static const notePh = 'note';
  static const saveNote = 'Save note';

  static const battery = 'Battery';
  static const firmware = 'Firmware';
  static const waiting = 'Waiting';
  static const pendants = 'Pendants';
  static const install = 'Install';
  static const installing = 'Installing';

  static const proposals = 'Proposals';
  static const archive = 'Archive';
  static const approve = 'Approve';
  static const deny = 'Deny';
  static const deploy = 'Deploy';
  static const model = 'Model';
  static const pair = 'Pair';
  static const paired = 'Paired';
  static const feeds = 'Feeds';
  static const system = 'System';
  static const spend = 'Spend';
  static const tokensIn = 'in';
  static const tokensOut = 'out';
  static const cached = 'cached';
  static const answered = 'answered';
  static const server = 'Server';
  static const texts = 'Texts';
  static const storage = 'Storage';
  static const backup = 'Backup';
  static const backups = 'Backups';
  static const restore = 'Restore';
  static const updates = 'Updates';
  static const gb = 'GB';
  static const daysUnit = 'days';
  static const thousand = 'K';
  static const connect = 'Connect';
  static const save = 'Save';
  static const change = 'Change';
  static const code = 'Code';
  static const codePh = 'code';
  static const scanCode = 'Scan code';
  static const endpoint = 'Endpoint';
  static const key = 'Key';
  static const bucket = 'Bucket';
  static const secret = 'Secret';
  static const region = 'Region';
  static const secondDisk = 'Second disk';
  static const offsite = 'Offsite';
  static const githubToken = 'GitHub token';
  static const mechanic = 'Mechanic';
  static const backupKey = 'Backup key';
  static const cookies = 'Cookies';
  static const roleMain = 'Main';
  static const roleSub = 'Sub';
  static const roleStandIn = 'Stand-in';
  static const roleFallback = 'Fallback';

  // The app's own tailnet node (Settings → Pair; conventions: the tailnet).
  static const tailnet = 'Tailnet';
  static const joined = 'joined';
  static const joining = 'joining';
  static const notJoined = 'not joined';
  static const keyExpired = 'key expired';
  static const phoneKeyExpires = 'Phone key expires';
  static const control = 'Control';
  static const controlPh = 'control';
  static const join = 'Join';
  static const boxKeyExpires = 'Box key expires';

  // The door (Settings → Claude; conventions: the Claude card), and the source a message
  // through it carries on its STAMP line.
  static const claude = 'Claude';
  static const status = 'Status';
  static const revoke = 'Revoke';
  static const copy = 'Copy';
  static const url = 'URL';
  static const token = 'Token';

  static const weekdays = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
  static const dows = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
  static const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  static const dot = ' · ';
  static const none = '—';

  static const all = <String>[
    plebian, wordmark, menu, chat, journal, tasks, omi, settings, openTasks, back, open, close, live, syncing, outOfRange, charging,
    unreachable, queued, refused, days, taps, showDays, showTaps, search, searchPh, heard, heardTitle, said, tap, tapped,
    tapsCount, messages, you, viaOmi, viaApp, message, messagePh, send, removeQuote, discuss, answer, pending,
    approved, denied, placed, dropped, failed, question, draft, kept, breakage, security, idea, replay, asDrafted,
    changed, turnedDown, play, pause, note, notePh, saveNote, battery, firmware, waiting, pendants, install, installing, proposals,
    archive, approve, deny, deploy, model, pair, paired, feeds, system, spend, tokensIn, tokensOut, cached, answered,
    server, texts, storage, backup, backups, restore, updates, gb, daysUnit, thousand, connect, save, change, code, codePh, scanCode,
    endpoint, key, bucket, secret, region, secondDisk, offsite, githubToken, mechanic,
    backupKey, cookies, roleMain, roleSub, roleStandIn, roleFallback,
    tailnet, joined, joining, notJoined, keyExpired, phoneKeyExpires, control, controlPh, join, boxKeyExpires,
    claude, status, revoke, copy, url, token,
    ...weekdays, ...dows, ...months, dot, none,
  ];
}
