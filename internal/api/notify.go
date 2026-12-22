package api

import "time"

// Event codes say what an event (GET /v1/events) is, for events worth
// telling people about; Event.code with its values in Event.args. Events
// without a code are only in the log. Notifications are made from the
// codes in Events; those in QuietEvents are only listed (Home shows the
// latest).
const (
	EvSubExpired      = "sub.expired"             // name, date: the plan expired
	EvSubExhausted    = "sub.exhausted"           // name: no data left
	EvSubExpiring     = "sub.expiring"            // name, date: expires within 7 days
	EvSubLow          = "sub.low"                 // name: 90% of the data used
	EvGroupFailover   = "group.failover"          // group, from, to: an automatic group left a line that stopped answering
	EvGroupSmart      = "group.smart"             // group, from, to, reason: a smart group moved to a member that scores better
	EvUpdateAvailable = "update.available"        // version, current: a newer Linker is out
	EvTUNFailed       = "tun.failed"              // error: enhanced mode could not start; back to normal mode
	EvHelperLost      = "helper.lost"             // the Linker Helper stopped answering while enhanced mode is on
	EvHelperReconnect = "helper.reconnect_failed" // error: the Linker Helper was updated, but Linker could not connect again in it
	EvHelperRecovered = "helper.recovered"        // the Linker Helper restarted unexpectedly and Linker reconnected by itself
	EvHelperGaveUp    = "helper.recover_failed"   // error: the Linker Helper restarted unexpectedly and Linker could not reconnect
	EvNetPolicy       = "netpolicy.applied"       // name: a network policy took effect on the network Linker is on
	EvTempExpired     = "temp.expired"            // subject: a temporary rule ended
	EvModuleUpdate    = "module.update"           // name: a newer version of a remote module waits to be applied
	EvBackupFailed    = "backup.failed"           // count: scheduled backups failed this many times in a row (said once, until one works)
	EvUploadFailed    = "backup.upload_failed"    // count: WebDAV uploads failed this many times in a row (said once, until one works)

	EvCoreStarted   = "core.up"           // listen: the core started
	EvCoreStopped   = "core.down"         // the core was stopped
	EvCoreReloaded  = "core.restarted"    // change: the core took new settings, so open connections restarted; change is the summary code of what changed, when known
	EvTUNOn         = "tun.on"            // enhanced mode is on
	EvTUNOff        = "tun.off"           // enhanced mode is off
	EvGroupPicked   = "group.picked"      // group, to: an automatic group moved to a faster line
	EvGroupChosen   = "group.chosen"      // group, to: the person chose a line
	EvGroupBack     = "group.back"        // group, from, to: a fallback group went back to a line it prefers
	EvGroupNoAnswer = "group.no_answer"   // group, count: none of its lines answered the speed test; it stays where it is
	EvSubRefreshed  = "sub.refreshed"     // names, lines: subscriptions updated; lines they have now
	EvSubFailed     = "sub.update_failed" // name: an update failed; the lines from before stay
	EvProxyRestored = "proxy.restored"    // something turned the system proxy off; Linker turned it on again
	EvProxyTaken    = "proxy.taken"       // server: the system proxy points at another program's proxy now
	EvProxyLeftOff  = "proxy.left_off"    // the system proxy kept being turned off; Linker leaves it off
)

// Events lists every event code with the names of its values.
var Events = map[string][]string{
	EvSubExpired: {"name", "date"}, EvSubExhausted: {"name"}, EvSubExpiring: {"name", "date"}, EvSubLow: {"name"},
	EvGroupFailover:   {"group", "from", "to"},
	EvGroupSmart:      {"group", "from", "to", "reason"},
	EvUpdateAvailable: {"version", "current"},
	EvTUNFailed:       {"error"}, EvHelperLost: nil, EvHelperReconnect: {"error"}, EvHelperRecovered: nil, EvHelperGaveUp: {"error"},
	EvNetPolicy:   {"name"},
	EvTempExpired: {"subject"}, EvModuleUpdate: {"name"},
	EvBackupFailed: {"count"}, EvUploadFailed: {"count"},
}

// QuietEvents lists the codes that never notify, with the names of their
// values: everyday events, said in the person's language on Home.
var QuietEvents = map[string][]string{
	EvCoreStarted: {"listen"}, EvCoreStopped: nil, EvCoreReloaded: {"change"},
	EvTUNOn: nil, EvTUNOff: nil,
	EvGroupPicked: {"group", "to"}, EvGroupChosen: {"group", "to"}, EvGroupBack: {"group", "from", "to"}, EvGroupNoAnswer: {"group", "count"},
	EvSubRefreshed: {"names", "lines"}, EvSubFailed: {"name"},
	EvProxyRestored: nil, EvProxyTaken: {"server"}, EvProxyLeftOff: nil,
}

// Notification categories: each can be turned on or off.
const (
	NoteSubscription = "subscription" // a plan expiring, expired or running out of data
	NoteEnhanced     = "enhanced"     // enhanced mode failed, or the Helper stopped answering
	NoteUpdate       = "update"       // a newer Linker is out
	NoteFailover     = "failover"     // an automatic group switched away from a line that stopped answering
	NoteNetwork      = "network"      // a network policy took effect
	NoteTemporary    = "temporary"    // a temporary rule ended
	NoteModules      = "modules"      // a module has a newer version to look at
	NoteSmart        = "smart"        // a smart group moved to a member that scores better
	NoteBackup       = "backup"       // scheduled backups or their WebDAV uploads keep failing
)

// NoteCategories are the categories in display order, and NoteDefaults
// whether each is on when the person has not chosen.
var (
	NoteCategories = []string{NoteSubscription, NoteEnhanced, NoteUpdate, NoteFailover, NoteNetwork, NoteTemporary, NoteModules, NoteSmart, NoteBackup}
	NoteDefaults   = map[string]bool{NoteSubscription: true, NoteEnhanced: true, NoteUpdate: true, NoteFailover: false, NoteNetwork: false, NoteTemporary: false, NoteModules: true, NoteSmart: false, NoteBackup: true}
)

// Notification is something Linker tells people about: made from a coded
// event when its category is on, at most once an hour for the same thing.
// Text is English; apps translate code and args (Events). Page is the
// app page that shows more: subscriptions, locations, settings, home, or
// whats-new (Settings with the release notes open).
// Texts carry names only, never addresses or secrets.
type Notification struct {
	ID       int64             `json:"id"`
	Time     time.Time         `json:"time"`
	Category string            `json:"category"`
	Code     string            `json:"code"`
	Args     map[string]string `json:"args,omitempty"`
	Text     string            `json:"text"`
	Page     string            `json:"page"`
}

// Notifications is GET /v1/notifications: the switches (every category,
// with its current value) and the recent notifications, oldest first;
// with ?since=<id>, only newer ones. Kept in memory: a restart forgets
// them, not the switches.
type Notifications struct {
	Settings map[string]bool `json:"settings"`
	Recent   []Notification  `json:"recent"`
}

// NotificationSettings is PATCH /v1/notifications: the categories to turn
// on or off; others keep their value.
type NotificationSettings struct {
	Settings map[string]bool `json:"settings"`
	DryRun   bool            `json:"dry_run,omitempty"`
}
