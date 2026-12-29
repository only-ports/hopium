// Package node turns the description into files for a node, compares them with what is there and
// puts them in place.
package node

// Where things are on a node.
const (
	User    = "hopium-node"
	etcDir  = "/etc/hopium-node/"
	libDir  = "/usr/local/lib/hopium-node/"
	runDir  = "/run/hopium-node/"
	unitDir = "/etc/systemd/system/"

	xrayConfig  = etcDir + "xray.json"
	gateConfig  = etcDir + "gate.json"
	listFile    = etcDir + "node.json"        // what is here, without secrets
	description = etcDir + "description.yaml" // that was applied last
	manifest    = etcDir + "manifest"

	xrayBinary = libDir + "xray"
	gateBinary = libDir + "hopium-gate"
	xrayUnit   = "hopium-node-xray.service"
	gateUnit   = "hopium-node-gate.service"

	apiSocket  = runDir + "api.sock"  // the control of Xray
	xraySocket = runDir + "xray.sock" // from the gate to Xray
)
