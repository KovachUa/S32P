package csi

import (
	"context"
	"errors"
	"net/rpc"
)

// P2PAgentClient defines the methods to communicate with the local P2P daemon
type P2PAgentClient interface {
	MountVolume(ctx context.Context, bucketName string, mountPath string) error
	UnmountVolume(ctx context.Context, bucketName string, mountPath string) error
	Close() error
}

type p2pAgentClientImpl struct {
	client *rpc.Client
}

// MountArgs holds arguments for RPC calls (must match agent server)
type MountArgs struct {
	BucketName string
	MountPath  string
}

// MountReply holds the reply
type MountReply struct {
	Success bool
	Error   string
}

// NewP2PAgentClient connects to the P2P daemon over a Unix Domain Socket via net/rpc
func NewP2PAgentClient(socketPath string) (P2PAgentClient, error) {
	client, err := rpc.Dial("unix", socketPath)
	if err != nil {
		return nil, err
	}
	return &p2pAgentClientImpl{client: client}, nil
}

func (c *p2pAgentClientImpl) MountVolume(ctx context.Context, bucketName string, mountPath string) error {
	args := MountArgs{BucketName: bucketName, MountPath: mountPath}
	var reply MountReply
	
	err := c.client.Call("AgentRPC.MountVolume", &args, &reply)
	if err != nil {
		return err
	}
	if !reply.Success {
		return errors.New(reply.Error)
	}
	return nil
}

func (c *p2pAgentClientImpl) UnmountVolume(ctx context.Context, bucketName string, mountPath string) error {
	args := MountArgs{BucketName: bucketName, MountPath: mountPath}
	var reply MountReply
	
	err := c.client.Call("AgentRPC.UnmountVolume", &args, &reply)
	if err != nil {
		return err
	}
	if !reply.Success {
		return errors.New(reply.Error)
	}
	return nil
}

func (c *p2pAgentClientImpl) Close() error {
	if c.client != nil {
		return c.client.Close()
	}
	return nil
}
