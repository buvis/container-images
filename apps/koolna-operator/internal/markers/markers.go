// Package markers holds the koolna bootstrap paths the pod spec uses.
// Protocol: see apps/koolna-git-clone/README.md.
package markers

const (
	KoolnaDir       = "/cache/.koolna"
	BootstrapScript = KoolnaDir + "/bootstrap.sh"
	GitConfig       = KoolnaDir + "/.gitconfig"
	PidFile         = KoolnaDir + "/pid"
)
