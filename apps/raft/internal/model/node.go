package model

import (
    "context"
    "errors"
    "encoding/json"
    "strconv"
    "fmt"
    "net"
    "os"
    "path/filepath"
    "time"

    "github.com/hashicorp/go-hclog"
    "github.com/hashicorp/raft"
    raftboltdb "github.com/hashicorp/raft-boltdb"
)

// Node represents a local Raft instance and its dependencies.
type Node struct {
    Config        *Config
    raft          *raft.Raft
    FSM           *FSM
    Logger        hclog.Logger
    transport     *raft.NetworkTransport
    monitorCancel context.CancelFunc
    logStore      *raftboltdb.BoltStore
    stableStore   *raftboltdb.BoltStore
    changeCache changePageCache
}

// IsLeader checks whether this node is the current Raft leader.
func (n *Node) IsLeader() bool {
    return n.raft.State() == raft.Leader
}

// GetLeader returns the currently known leader address and ID.
func (n *Node) GetLeader() (string, string) {
    addr, nodeID := n.raft.LeaderWithID()
    return string(addr), string(nodeID)
}

// State returns the current local Raft state.
func (n *Node) State() string {
    return n.raft.State().String()
}

// NodeID returns the configured node identifier.
func (n *Node) NodeID() string {
    return n.Config.NodeID
}

// RemoveServer removes the local node from Raft membership when called on the leader.
func (n *Node) RemoveServer() raft.IndexFuture {
    return n.raft.RemoveServer(raft.ServerID(n.NodeID()), 0, 0)
}

// SetupRaft initializes Raft, storage, transport, and cluster alert monitoring.
func (n *Node) SetupRaft() (setupErr error) {
    // Clean up every resource acquired before a startup failure.
    ctx, cancel := context.WithCancel(context.Background())
    n.monitorCancel = cancel
    defer func() {
        if setupErr != nil {
            setupErr = errors.Join(setupErr, n.Shutdown())
        }
    }()

    // Create data directory.
    if err := os.MkdirAll(n.Config.DataDir, 0755); err != nil {
        return fmt.Errorf("failed to create data directory: %w", err)
    }

    // Configure Raft and its filtered logger.
    raftConfig := raft.DefaultConfig()
    raftConfig.LocalID = raft.ServerID(n.Config.NodeID)

    filteredOutput := NewRaftLogFilter(os.Stdout, n.Config.RaftLogInterval)

    raftConfig.Logger = hclog.New(&hclog.LoggerOptions{
        Name:   "raft",
        Level:  n.Logger.GetLevel(),
        Output: filteredOutput,
    })

    // Preserve existing Raft timing settings.
    raftConfig.HeartbeatTimeout = 1000 * time.Millisecond
    raftConfig.ElectionTimeout = 1000 * time.Millisecond
    raftConfig.CommitTimeout = 500 * time.Millisecond
    raftConfig.LeaderLeaseTimeout = 500 * time.Millisecond

    // Configure TCP transport.
    listenAddr := fmt.Sprintf("%s:%d", n.Config.BindAddress, n.Config.RaftPort)
    advertiseAddr := fmt.Sprintf("%s:%d", n.Config.AdvertiseAddress, n.Config.RaftPort)

    advertiseTCP, err := net.ResolveTCPAddr("tcp", advertiseAddr)
    if err != nil {
        return fmt.Errorf("resolve Raft address: %w", err)
    }

    transport, err := raft.NewTCPTransport(listenAddr, advertiseTCP, 3, 10*time.Second, filteredOutput)
    if err != nil {
        return fmt.Errorf("create Raft transport: %w", err)
    }

    n.transport = transport

    // Initialize persistent Raft stores.
    logStore, err := raftboltdb.NewBoltStore(filepath.Join(n.Config.DataDir, "raft-log.db"))
    if err != nil {
        return fmt.Errorf("create Raft log store: %w", err)
    }

    n.logStore = logStore

    stableStore, err := raftboltdb.NewBoltStore(filepath.Join(n.Config.DataDir, "raft-stable.db"))
    if err != nil {
        return fmt.Errorf("create Raft stable store: %w", err)
    }

    n.stableStore = stableStore

    snapshotStore, err := raft.NewFileSnapshotStore(n.Config.DataDir, 2, os.Stdout)
    if err != nil {
        return fmt.Errorf("create Raft snapshot store: %w", err)
    }

    // Initialize Raft.
    r, err := raft.NewRaft(raftConfig, n.FSM, logStore, stableStore, snapshotStore, transport)
    if err != nil {
        return fmt.Errorf("initialize Raft: %w", err)
    }

    n.raft = r

    // Observe local leadership changes.
    go func() {
        for {
            select {
            case <-ctx.Done():
                return
            case isLeader, ok := <-n.raft.LeaderCh():
                if !ok {
                    return
                }
            if isLeader {
                n.Logger.Info("node became leader", "node_id", n.Config.NodeID, "time", time.Now().Format("2006-01-02 15:04:05.000"))
                }
            }
        }
    }()

    // Bootstrap a new cluster when requested.
    if n.Config.Bootstrap {
        configuration := raft.Configuration{
            Servers: []raft.Server{
                {
                    ID:      raft.ServerID(n.Config.NodeID),
                    Address: transport.LocalAddr(),
                },
            },
        }

        if err := r.BootstrapCluster(configuration).Error(); err != nil {
            return fmt.Errorf("bootstrap Raft cluster: %w", err)
        }

        n.Logger.Info("cluster bootstrapped", "node_id", n.Config.NodeID)
    }

    // Start alert monitoring when both external endpoints are configured.
    if n.Config.ClusterAlertFireURL != "" && n.Config.ClusterAlertResolveURL != "" {
        go n.watchClusterChanges(ctx)
    }

    return nil
}

// Join adds a voting node to the Raft cluster.
func (n *Node) Join(nodeID, addr string) error {
    if !n.IsLeader() {
        return fmt.Errorf("not the leader")
    }

    n.Logger.Info("received join request", "node_id", nodeID, "addr", addr)

    f := n.raft.AddVoter(raft.ServerID(nodeID), raft.ServerAddress(addr), 0, 0)
    if err := f.Error(); err != nil {
        return err
    }

    n.Logger.Info("node joined successfully", "node_id", nodeID)
    return nil
}

// Shutdown stops background work and Raft, then closes the remaining resources.
func (n *Node) Shutdown() error {
    var shutdownErr error

    // Cancel Mongo retries before waiting for Raft to stop.
    if n.FSM!=nil && n.FSM.mongo!=nil {n.FSM.mongo.cancel()}

    // Cancel monitoring and leadership observation before stopping Raft.
    if n.monitorCancel != nil {
        n.monitorCancel()
    }
    if n.raft != nil {
        shutdownErr = n.raft.Shutdown().Error()
    }

    // Close transport and stores, including resources from a failed startup.
    if n.transport != nil {
        shutdownErr = errors.Join(shutdownErr, n.transport.Close())
    }
    if n.logStore != nil {
        shutdownErr = errors.Join(shutdownErr, n.logStore.Close())
        n.logStore = nil
    }
    if n.stableStore != nil {
        shutdownErr = errors.Join(shutdownErr, n.stableStore.Close())
        n.stableStore = nil
    }
    // Release the startup Mongo connection after Raft has stopped.
    if n.FSM!=nil && n.FSM.mongo!=nil {
        shutdownErr=errors.Join(shutdownErr,n.FSM.mongo.Close())
    }
    return shutdownErr
}

// Apply submits a command to the Raft cluster.
func (n *Node) Apply(cmd []byte) (ApplyResult,error) {
    if !n.IsLeader() {
        return ApplyResult{},fmt.Errorf("not the leader")
    }

    // Wait for Raft, then check the FSM execution result.
    future := n.raft.Apply(cmd, 10*time.Second)
    if err := future.Error(); err != nil {
        return ApplyResult{},err
    }
    if err, ok := future.Response().(error); ok {
        return ApplyResult{},err
    }
    result,ok:=future.Response().(ApplyResult)
    if !ok {return ApplyResult{},fmt.Errorf("unexpected FSM response: %T",future.Response())}
    return result,nil
}

// GetChange reads one retained command already applied to this node's FSM.
func (n *Node) GetChange(index uint64) (Change, bool, error) {
    if index == 0 || index > n.appliedIndex() { return Change{},false,nil }
    var entry raft.Log
    if err:=n.logStore.GetLog(index,&entry); err!=nil {
        if errors.Is(err,raft.ErrLogNotFound) {return Change{},false,nil}
        return Change{},false,err
    }
    change,ok:=changeFromLog(entry)
    return change,ok,nil
}

// Changes reads only a page into memory; the history itself stays in BoltDB.
func (n *Node) Changes(index uint64,limit int) (page ChangePage, readErr error) {
    // Serialize page reads so concurrent polling cannot rebuild the same cache.
    cache:=&n.changeCache
    cache.mu.Lock()
    defer cache.mu.Unlock()
    page=ChangePage{Changes:make([]Change,0),NextIndex:index}
    // Exclude commands still waiting for FSM execution and skip compacted entries.
    upper:=n.appliedIndex()
    if limit<=0 || index>=upper {return page,nil}
    first,err:=n.logStore.FirstIndex()
    if err!=nil {return page,err}
    if first==0 {return page,nil}
    // Reuse a page only while both applied and retention bounds are unchanged.
    if cache.valid && cache.index==index && cache.limit==limit && cache.first==first && cache.applied==upper {
        return cloneChangePage(cache.page),nil
    }
    cache.valid=false
    cache.page=ChangePage{}
    cacheFirst:=first
    defer func() {
        if readErr!=nil {return}
        // Cap retained payload plus per-entry overhead; oversized pages bypass caching.
        size:=0
        for _,change:=range page.Changes {
            size+=len(change.Key)+len(change.Value)+128
            if size>4*1024*1024 {return}
        }
        cache.index,cache.limit,cache.first,cache.applied=index,limit,cacheFirst,upper
        cache.page=cloneChangePage(page)
        cache.valid=true
    }()

    start:=index+1
    if start<first {start=first}

    // Skip internal Raft entries and stop after one page plus a lookahead.
    for current:=start;current<=upper;current++ {
        var entry raft.Log
        err:=n.logStore.GetLog(current,&entry)
        if errors.Is(err,raft.ErrLogNotFound) {
            // Compaction can advance the first index while this page is read.
            first,err = n.logStore.FirstIndex()
            if err!=nil {return page,err}
            if first==0 || first>upper {return page,nil}
            if current==upper {break}
            if first>current {current=first-1}
            continue
        }
        if err!=nil {return page,err}
        if change,ok:=changeFromLog(entry);ok {
            if len(page.Changes)==limit {page.HasMore=true;return page,nil}
            page.Changes=append(page.Changes,change)
            page.NextIndex=change.Index
        }
        if current==upper {break}
    }
    return page,nil
}

// changeFromLog excludes internal entries and commands the FSM would reject.
func changeFromLog(entry raft.Log) (Change,bool) {
    if entry.Type!=raft.LogCommand {return Change{},false}
    var cmd Command
    if json.Unmarshal(entry.Data,&cmd)!=nil || (cmd.Op!="set" && cmd.Op!="delete") {return Change{},false}
    change:=Change{Index:entry.Index,Term:entry.Term,Key:cmd.Key,Deleted:cmd.Op=="delete"}
    if !change.Deleted {
        change.Value=json.RawMessage(cmd.Value)
        if !json.Valid(change.Value) {change.Value,_=json.Marshal(cmd.Value)}
    }
    return change,true
}

// appliedIndex includes a restored snapshot only after Raft has completed Restore.
func (n *Node) appliedIndex() uint64 {
    if index:=n.FSM.AppliedIndex();index>0 {return index}
    // Snapshot metadata is published by Raft after successful FSM restoration.
    index,_:=strconv.ParseUint(n.raft.Stats()["last_snapshot_index"],10,64)
    return index
}

// MongoFailure is nil when direct Mongo persistence is not configured.
func (n *Node) MongoFailure() <-chan error {
    if n.FSM==nil || n.FSM.mongo==nil {return nil}
    return n.FSM.mongo.Failure()
}
