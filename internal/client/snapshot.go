// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"errors"
	"fmt"
)

const SnapshotQuery = `
fragment SnapshotGroupFrag on SnapshotGroupNode {
  id
  virtualHostList(first: 100) { edges { node { id } } }
  snapshotList(syncWithNetapp: false, first: 100) { edges { node {
    id
    note
    createdAt
    expiresAt
  } } }
}

query get($id: GlobalID!) {
  data: snapshotGroup(id: $id, required: false) { ...SnapshotGroupFrag }
}
query datastore($id: GlobalID!) {
  data: snapshotGroup(id: $id, required: false) {
    snapshotList(syncWithNetapp: false, first: 100) {
      edges { node { id volume { isDatastore } } }
    }
  }
}
mutation create($input: SnapshotCreateConsistentInput!) {
  data: snapshotCreateConsistent(input: $input) {
    __typename
    ... on SnapshotConsistentCreateResult {
      taskExecution { id }
      snapshotGroup { id }
    }
    ... on ValidationErrors { message errors { field messages } }
    ... on Error { message }
  }
}
mutation updateRetention($snapshot: GlobalID!, $retention: Int!) {
  data: snapshotUpdateRetention(input: {snapshot: $snapshot, retention: $retention}) {
    __typename
    ... on SnapshotNode { id }
    ... on ValidationErrors { message errors { field messages } }
    ... on Error { message }
  }
}
mutation delete($snapshots: [GlobalID!]!) {
  data: snapshotDeleteBulk(input: {snapshotList: $snapshots}) {
    __typename
    ... on TaskExecutionNode { id }
    ... on ValidationErrors { message errors { field messages } }
    ... on Error { message }
  }
}
`

type SnapshotGQL struct {
	NodeGQL

	Note      string
	CreatedAt *string
	ExpiresAt *string
}

type ConnectionSnapshotGQL struct{ ConnectionGQL[*SnapshotGQL] }

type SnapshotGroupGQL struct {
	NodeGQL

	VirtualHosts ConnectionNodeGQL     `json:"virtualHostList"`
	Snapshots    ConnectionSnapshotGQL `json:"snapshotList"`
}

var ErrNoSingleDatastoreSnapshot = errors.New("no single datastore snapshot")

func (c *OCPClient) GetSnapshotGroup(ctx context.Context, id string, opts ...*DoOpts) (*SnapshotGroupGQL, error) {
	var res struct{ Data *SnapshotGroupGQL }
	if err := c.Do(
		ctx,
		GQLRequest{Query: SnapshotQuery, Variables: map[string]interface{}{"id": id}, Operation: "get"},
		&res,
		opts...,
	); err != nil {
		return nil, err
	}
	if res.Data == nil || len(res.Data.Snapshots.Edges) == 0 {
		return nil, nil
	}
	return res.Data, nil
}

func (c *OCPClient) GetDatastoreSnapshotID(ctx context.Context, groupID string, virtualHostID string, opts ...*DoOpts) (string, error) {
	var res struct {
		Data *struct {
			Snapshots struct {
				ConnectionGQL[*struct {
					NodeGQL

					Volume struct {
						IsDatastore bool `json:"isDatastore"`
					}
				}]
			} `json:"snapshotList"`
		}
	}
	if err := c.Do(
		ctx,
		GQLRequest{
			Query:     SnapshotQuery,
			Variables: map[string]interface{}{"id": groupID},
			Operation: "datastore",
		},
		&res,
		opts...,
	); err != nil {
		return "", err
	}

	var ids []string
	if res.Data != nil {
		for _, edge := range res.Data.Snapshots.Edges {
			if edge.Node.Volume.IsDatastore {
				ids = append(ids, edge.Node.ID)
			}
		}
	}
	if len(ids) != 1 {
		return "", fmt.Errorf(
			"%w: found %d datastore snapshots of virtual host %s in snapshot group %s",
			ErrNoSingleDatastoreSnapshot, len(ids), virtualHostID, groupID,
		)
	}
	return ids[0], nil
}
