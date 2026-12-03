package docker

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/wfaler/rig/internal/herdr"
)

// ContainerWorkspace is where the project directory is mounted inside the
// container, and the container's working directory.
const ContainerWorkspace = "/workspace"

// FindContainer returns container ID if it exists, empty string otherwise
func (c *Client) FindContainer(ctx context.Context, name string) (string, error) {
	containers, err := c.cli.ContainerList(ctx, container.ListOptions{
		All: true, // Include stopped containers
	})
	if err != nil {
		return "", fmt.Errorf("listing containers: %w", err)
	}

	// Container names in Docker API are prefixed with "/"
	searchName := "/" + name
	for _, ctr := range containers {
		for _, n := range ctr.Names {
			if n == searchName {
				return ctr.ID, nil
			}
		}
	}
	return "", nil
}

// CreateContainer creates a new container with DinD support
func (c *Client) CreateContainer(ctx context.Context, cfg ContainerConfig) (string, error) {
	// Parse port bindings
	exposedPorts, portBindings, err := parsePortMappings(cfg.Ports)
	if err != nil {
		return "", fmt.Errorf("parsing ports: %w", err)
	}

	// Build environment slice
	envSlice := make([]string, 0, len(cfg.Env)+4)
	for k, v := range cfg.Env {
		envSlice = append(envSlice, fmt.Sprintf("%s=%s", k, v))
	}
	// Expose the host path of /workspace so in-container tooling (e.g. agents
	// spawning sibling herdr panes) can reference the project by its host path.
	envSlice = append(envSlice, fmt.Sprintf("%s=%s", EnvHostWorkdir, cfg.WorkDir))
	// Expose the herdr TCP bridge port so the entrypoint can start the
	// socat unix-socket shim (macOS path).
	if cfg.HerdrProxyPort != 0 {
		envSlice = append(envSlice, fmt.Sprintf("%s=%d", herdr.EnvProxyPort, cfg.HerdrProxyPort))
	}
	// Record the user namespace mode, which engines do not report back
	// faithfully on inspect.
	if cfg.UsernsMode != "" {
		envSlice = append(envSlice, fmt.Sprintf("%s=%s", EnvUsernsMode, cfg.UsernsMode))
	}
	// Tell tools in the container what is mounted, and record it so a
	// change in mounts can be detected.
	mountsValue, err := MountsEnvValue(cfg.WorkDir, cfg.Mounts)
	if err != nil {
		return "", err
	}
	envSlice = append(envSlice, fmt.Sprintf("%s=%s", EnvMounts, mountsValue))

	// Container configuration
	containerCfg := &container.Config{
		Image:        cfg.ImageRef,
		Cmd:          cfg.Command,
		Env:          envSlice,
		ExposedPorts: exposedPorts,
		Tty:          true,
		OpenStdin:    true,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		WorkingDir:   ContainerWorkspace,
	}

	// Base mounts: project directory, plus the engine socket for DinD
	// (testcontainers) when the caller resolved a usable one. The path varies
	// by engine — rootless Podman and rootless Docker keep theirs under
	// $XDG_RUNTIME_DIR — so it is never hardcoded here.
	binds := []string{
		fmt.Sprintf("%s:%s:rw", cfg.WorkDir, ContainerWorkspace),
	}
	if cfg.DockerSocketHostPath != "" {
		binds = append(binds, fmt.Sprintf("%s:%s", cfg.DockerSocketHostPath, ContainerDockerSocket))
	}
	// When running inside herdr, bind-mount its control socket so the
	// containerized agent can drive herdr over the socket API.
	if cfg.HerdrSocketHostPath != "" {
		binds = append(binds, fmt.Sprintf("%s:%s", cfg.HerdrSocketHostPath, herdr.ContainerSocketPath))
	}
	// The extra mounts from .rig.yml come after the built-in ones.
	binds = append(binds, MountBinds(cfg.Mounts)...)

	// Host configuration with mounts
	hostCfg := &container.HostConfig{
		Binds:         binds,
		PortBindings:  portBindings,
		Privileged:    false, // Socket mount doesn't need privileged mode
		NetworkMode:   "bridge",
		RestartPolicy: container.RestartPolicy{Name: "no"},
		UsernsMode:    container.UsernsMode(cfg.UsernsMode),
		// Add host.docker.internal for Linux (Docker Desktop on Mac/Windows adds this automatically)
		ExtraHosts: []string{"host.docker.internal:host-gateway"},
	}

	resp, err := c.cli.ContainerCreate(ctx, containerCfg, hostCfg, nil, nil, cfg.ContainerName)
	if err != nil {
		return "", fmt.Errorf("creating container: %w", err)
	}

	return resp.ID, nil
}

// StartContainer starts an existing container
func (c *Client) StartContainer(ctx context.Context, containerID string) error {
	if err := c.cli.ContainerStart(ctx, containerID, container.StartOptions{}); err != nil {
		return fmt.Errorf("starting container: %w", err)
	}
	return nil
}

// StopContainer stops a running container
func (c *Client) StopContainer(ctx context.Context, containerID string) error {
	if err := c.cli.ContainerStop(ctx, containerID, container.StopOptions{}); err != nil {
		return fmt.Errorf("stopping container: %w", err)
	}
	return nil
}

// WaitContainer waits for a container to reach a non-running state
func (c *Client) WaitContainer(ctx context.Context, containerID string) error {
	statusCh, errCh := c.cli.ContainerWait(ctx, containerID, container.WaitConditionNotRunning)
	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("waiting for container: %w", err)
		}
	case <-statusCh:
		// Container stopped
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// RemoveContainer removes a container
func (c *Client) RemoveContainer(ctx context.Context, containerID string, force bool) error {
	if err := c.cli.ContainerRemove(ctx, containerID, container.RemoveOptions{Force: force}); err != nil {
		return fmt.Errorf("removing container: %w", err)
	}
	return nil
}

// IsContainerRunning checks if a container is currently running
func (c *Client) IsContainerRunning(ctx context.Context, containerID string) (bool, error) {
	info, err := c.cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return false, fmt.Errorf("inspecting container: %w", err)
	}
	return info.State.Running, nil
}

// GetContainerImageID returns the ID of the image a container was created
// from. The ID is compared rather than the reference because engines do not
// echo the reference back verbatim: Podman reports "rig-foo:tag" as
// "docker.io/library/rig-foo:tag".
func (c *Client) GetContainerImageID(ctx context.Context, containerID string) (string, error) {
	info, err := c.cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return "", fmt.Errorf("inspecting container: %w", err)
	}
	return info.Image, nil
}

// GetHerdrSocketHostPath returns the host source path of the herdr socket bind
// mount (destination herdr.ContainerSocketPath) for a container, or "" if none.
func (c *Client) GetHerdrSocketHostPath(ctx context.Context, containerID string) (string, error) {
	info, err := c.cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return "", fmt.Errorf("inspecting container: %w", err)
	}
	if info.HostConfig == nil {
		return "", nil
	}
	for _, bind := range info.HostConfig.Binds {
		// Binds are "source:destination[:options]".
		parts := strings.Split(bind, ":")
		if len(parts) >= 2 && parts[1] == herdr.ContainerSocketPath {
			return parts[0], nil
		}
	}
	return "", nil
}

// GetDockerSocketHostPath returns the host source path bind-mounted at
// ContainerDockerSocket for a container, or "" if the container has no such
// mount. Used to detect a container created against a different engine socket
// (e.g. after a Docker to Podman switch), which must be recreated.
func (c *Client) GetDockerSocketHostPath(ctx context.Context, containerID string) (string, error) {
	info, err := c.cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return "", fmt.Errorf("inspecting container: %w", err)
	}
	if info.HostConfig == nil {
		return "", nil
	}
	for _, bind := range info.HostConfig.Binds {
		parts := strings.Split(bind, ":")
		if len(parts) >= 2 && parts[1] == ContainerDockerSocket {
			return parts[0], nil
		}
	}
	return "", nil
}

// GetContainerEnvValue returns the value of an environment variable baked into
// a container's config at create time, or "" if unset.
func (c *Client) GetContainerEnvValue(ctx context.Context, containerID string, key string) (string, error) {
	info, err := c.cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return "", fmt.Errorf("inspecting container: %w", err)
	}
	if info.Config == nil {
		return "", nil
	}
	prefix := key + "="
	for _, kv := range info.Config.Env {
		if strings.HasPrefix(kv, prefix) {
			return strings.TrimPrefix(kv, prefix), nil
		}
	}
	return "", nil
}

// RigContainer represents a rig container with its status info
type RigContainer struct {
	Name    string
	ID      string
	Status  string
	Running bool
	Image   string
}

// ListRigContainers returns running containers with names starting with "rig-"
func (c *Client) ListRigContainers(ctx context.Context) ([]RigContainer, error) {
	containers, err := c.cli.ContainerList(ctx, container.ListOptions{
		All: false, // Only running containers
	})
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}

	var rigContainers []RigContainer
	for _, ctr := range containers {
		for _, name := range ctr.Names {
			// Container names in Docker API are prefixed with "/"
			if strings.HasPrefix(name, "/rig-") {
				rigContainers = append(rigContainers, RigContainer{
					Name:    strings.TrimPrefix(name, "/"),
					ID:      ctr.ID[:12],
					Status:  ctr.Status,
					Running: ctr.State == "running",
					Image:   ctr.Image,
				})
				break
			}
		}
	}
	return rigContainers, nil
}

// parsePortMappings converts port specs to Docker port structures
func parsePortMappings(ports []string) (nat.PortSet, nat.PortMap, error) {
	exposedPorts := nat.PortSet{}
	portBindings := nat.PortMap{}

	for _, spec := range ports {
		parts := strings.Split(spec, ":")

		var hostPort, containerPort string
		switch len(parts) {
		case 1:
			// Single port: same on host and container
			hostPort = parts[0]
			containerPort = parts[0]
		case 2:
			// host:container mapping
			hostPort = parts[0]
			containerPort = parts[1]
		default:
			return nil, nil, fmt.Errorf("invalid port spec: %s", spec)
		}

		// Validate ports are numbers
		if _, err := strconv.Atoi(hostPort); err != nil {
			return nil, nil, fmt.Errorf("invalid host port: %s", hostPort)
		}
		if _, err := strconv.Atoi(containerPort); err != nil {
			return nil, nil, fmt.Errorf("invalid container port: %s", containerPort)
		}

		natPort := nat.Port(containerPort + "/tcp")
		exposedPorts[natPort] = struct{}{}
		portBindings[natPort] = []nat.PortBinding{
			{
				HostIP:   "0.0.0.0",
				HostPort: hostPort,
			},
		}
	}

	return exposedPorts, portBindings, nil
}
