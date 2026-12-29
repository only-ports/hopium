# Words

**Server** or **node**: a machine Hopium manages. People say server, the file says `nodes`.

**Entry**: a way into a server: a protocol on a port.

**Route**: the places traffic goes through, in order.

**Place**: a position in a route. The first of its servers that works stands there, the others are **spare**.

**Exit**: a way out of a server besides its own address: a proxy or one more address.

**Filter**: a named list of sites and addresses. People say list, the file says `filters`. It says nothing about what to do with them.

**Rule**: a filter and what to do with it: block, leave at a server or use an exit. A **rule set** is rules with a name that
several routes share.

**Link**: the connection of one server to the next one in a route.

**Profile**: what a person receives. One profile can be used on several devices.

**Group**: profiles with the same routes, limit and last day.

**Limit**: how much traffic a profile or a whole group may use in a month or in all. **Spent** is who has reached it.

**Protocol** or **module**: a folder that describes how an entry, a profile and a link look.

**Gate**: the program of Hopium on a server. It serves the protocols that Xray does not know and takes away access whose
last day is over.

**Description**: the file `hopium.yaml`, what the owner wants.

**Applied description**: the copy of it that a server works by.

**Plan**: the difference between a server and the description.

**Waiting changes**: what the description says and servers do not do yet.

**Version**: the description as it was at some moment.

**Id**: the permanent name of an object, such as `anna-7k3f`. Keys are made from it. The **name** is a label and can change.

**Seed**: the secret all keys are made from.

**Revision**: the number of the keys of a profile. The next number makes the old link useless.

**Owner**: the one person who logs in to the panel.

**One-time code**: whoever types it becomes the owner of a new panel. It stands in the terminal.

**Spare code**: once replaces a code from the app, for the case when the phone is lost.
