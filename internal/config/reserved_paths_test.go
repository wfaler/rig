package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wfaler/rig/internal/config"
	"github.com/wfaler/rig/internal/docker"
	"github.com/wfaler/rig/internal/dockerfile"
	"github.com/wfaler/rig/internal/herdr"
)

// TestReservedMountPathsMatchTheContainerSetup pins the reserved mount
// targets defined in config to the paths the container setup really uses, so
// the copies cannot drift apart.
func TestReservedMountPathsMatchTheContainerSetup(t *testing.T) {
	assert.Equal(t, docker.ContainerWorkspace, config.ContainerWorkspace)
	assert.Equal(t, docker.ContainerDockerSocket, config.ContainerEngineSocket)
	assert.Equal(t, herdr.ContainerSocketPath, config.ContainerHerdrSocket)
	assert.Equal(t, dockerfile.RigStateDir, config.ContainerRigStateDir)
}
