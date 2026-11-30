//go:build unix

package pathtrust

// OwnerAndModeAreTrustedForTest exposes the owner and mode rule to the external test package.
var OwnerAndModeAreTrustedForTest = ownerAndModeAreTrusted
