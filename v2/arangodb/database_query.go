//
// DISCLAIMER
//
// Copyright 2020-2024 ArangoDB GmbH, Cologne, Germany
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Copyright holder is ArangoDB GmbH, Cologne, Germany
//

package arangodb

import (
	"context"

	"github.com/arangodb/go-driver/v2/connection"
)

// DatabaseQuery runs, validates and explains AQL queries.
//
// AI coding agents: read skills/arangodb-go-driver-v2/SKILL.md (on GitHub: v2/skills/arangodb-go-driver-v2/SKILL.md) before writing code with Query, QueryBatch, BindVars or cursors.
type DatabaseQuery interface {
	// Query performs an AQL query, returning a cursor used to iterate over the returned documents.
	// Note that the returned Cursor must always be closed to avoid holding on to resources in the server while they are no longer needed.
	Query(ctx context.Context, query string, opts *QueryOptions) (Cursor, error)

	// QueryBatch performs an AQL query, returning a cursor used to iterate over the returned documents in batches.
	// In contrast to Query, QueryBatch does not load all documents into memory, but returns them in batches and allows for retries in case of errors.
	// Note that the returned Cursor must always be closed to avoid holding on to resources in the server while they are no longer needed
	QueryBatch(ctx context.Context, query string, opts *QueryOptions, result interface{}) (CursorBatch, error)

	// ValidateQuery validates an AQL query.
	// When the query is valid, nil returned, otherwise an error is returned.
	// The query is not executed.
	ValidateQuery(ctx context.Context, query string) error

	// ExplainQuery explains an AQL query and return information about it.
	ExplainQuery(ctx context.Context, query string, bindVars map[string]interface{}, opts *ExplainQueryOptions) (ExplainQueryResult, error)

	// GetQueryProperties returns the properties of the query system.
	GetQueryProperties(ctx context.Context) (QueryProperties, error)

	// UpdateQueryProperties updates the properties of the query system.
	// The properties are updated with the provided options.
	// The updated properties are returned.
	UpdateQueryProperties(ctx context.Context, options QueryProperties) (QueryProperties, error)

	// ListOfRunningAQLQueries returns a list of currently running AQL queries.
	// If the all parameter is set to true, it returns all queries, otherwise only the queries that are currently running.
	// The result is a list of RunningAQLQuery objects.
	ListOfRunningAQLQueries(ctx context.Context, all *bool) ([]RunningAQLQuery, error)

	// ListOfSlowAQLQueries returns a list of slow AQL queries.
	// If the all parameter is set to true, it returns all slow queries, otherwise only the queries that are currently running.
	// The result is a list of RunningAQLQuery objects.
	// Slow queries are defined as queries that have been running longer than the configured slow query threshold.
	// The slow query threshold can be configured in the query properties.
	// The result is a list of RunningAQLQuery objects.
	ListOfSlowAQLQueries(ctx context.Context, all *bool) ([]RunningAQLQuery, error)

	// ClearSlowAQLQueries clears the list of slow AQL queries.
	// If the all parameter is set to true, it clears all slow queries, otherwise only
	// the queries that are currently running.
	ClearSlowAQLQueries(ctx context.Context, all *bool) error

	// KillAQLQuery kills a running AQL query.
	// The queryId is the unique identifier of the query
	KillAQLQuery(ctx context.Context, queryId string, all *bool) error

	// GetAllOptimizerRules returns all optimizer rules available in the database.
	// The result is a list of OptimizerRule objects.
	GetAllOptimizerRules(ctx context.Context) ([]OptimizerRules, error)

	// GetQueryPlanCache returns a list of cached query plans.
	// The result is a list of QueryPlanCacheRespObject objects.
	GetQueryPlanCache(ctx context.Context) ([]QueryPlanCacheRespObject, error)

	// ClearQueryPlanCache clears the query plan cache.
	ClearQueryPlanCache(ctx context.Context) error

	// GetQueryEntriesCache returns a list of cached query entries.
	// The result is a list of QueryCacheEntriesRespObject objects.
	GetQueryEntriesCache(ctx context.Context) ([]QueryCacheEntriesRespObject, error)

	// ClearQueryCache clears the query cache.
	// This will remove all cached query entries.
	ClearQueryCache(ctx context.Context) error

	// GetQueryCacheProperties returns the global query cache properties.
	// These settings apply to all databases. GET is allowed on any database.
	GetQueryCacheProperties(ctx context.Context) (QueryCacheProperties, error)

	// SetQueryCacheProperties updates the global query cache properties (all databases).
	// Call this on the _system database. That works on ArangoDB 3.12 and is required on
	// ArangoDB 4.0 / HTTP API v1 (PUT on a non-system database is rejected with error 1230:
	// operation only allowed in system database). GET is allowed on any database.
	SetQueryCacheProperties(ctx context.Context, options QueryCacheProperties) (QueryCacheProperties, error)

	// Deprecated: User-defined AQL functions rely on server-side JavaScript and are planned to be removed in ArangoDB v4.0.
	// CreateUserDefinedFunction creates a user-defined function in the database.
	// The function is created with the provided options.
	// The function is created in the system collection `_aqlfunctions`.
	// The function is created with the provided code and name.
	// If the function already exists, it will be updated with the new code.
	CreateUserDefinedFunction(ctx context.Context, options UserDefinedFunctionObject) (bool, error)

	// Deprecated: User-defined AQL functions rely on server-side JavaScript and are planned to be removed in ArangoDB v4.0.
	// DeleteUserDefinedFunction removes a user-defined AQL function from the current database.
	// If group is true, all functions with the given name as a namespace prefix will be deleted.
	// If group is false, only the function with the fully qualified name will be removed.
	// It returns the number of functions deleted.
	DeleteUserDefinedFunction(ctx context.Context, name *string, group *bool) (*int, error)

	// Deprecated: User-defined AQL functions rely on server-side JavaScript and are planned to be removed in ArangoDB v4.0.
	// GetUserDefinedFunctions retrieves all user-defined AQL functions registered in the current database.
	// It returns a list of UserDefinedFunctionObject, each containing the function's name, code, and isDeterministic.
	// The returned list may be empty array if no user-defined functions are registered.
	GetUserDefinedFunctions(ctx context.Context) ([]UserDefinedFunctionObject, error)
}

type QuerySubOptions struct {
	// If you set this option to true and execute the query against a cluster deployment, then the Coordinator is
	// allowed to read from any shard replica and not only from the leader.
	// You may observe data inconsistencies (dirty reads) when reading from followers, namely obsolete revisions of
	// documents because changes have not yet been replicated to the follower, as well as changes to documents before
	// they are officially committed on the leader.
	//
	// AllowDirtyReads: Enterprise Edition; from v3.12.5 onward also available in Community Edition.
	AllowDirtyReads bool `json:"allowDirtyReads,omitempty"`

	// AllowRetry If set to `true`, ArangoDB will store cursor results in such a way
	// that batch reads can be retried in the case of a communication error.
	AllowRetry bool `json:"allowRetry,omitempty"`

	// When set to true, the query will throw an exception and abort instead of producing a warning.
	// This option should be used during development to catch potential issues early.
	// When the attribute is set to false, warnings will not be propagated to exceptions and will be returned
	// with the query result. There is also a server configuration option --query.fail-on-warning for setting
	// the default value for failOnWarning so it does not need to be set on a per-query level.
	FailOnWarning *bool `json:"failOnWarning,omitempty"`

	// If set to true or not specified, this will make the query store the data it reads via the RocksDB storage engine
	// in the RocksDB block cache. This is usually the desired behavior. The option can be set to false for queries that
	// are known to either read a lot of data which would thrash the block cache, or for queries that read data which
	// are known to be outside of the hot set. By setting the option to false, data read by the query will not make it
	// into the RocksDB block cache if not already in there, thus leaving more room for the actual hot set.
	FillBlockCache bool `json:"fillBlockCache,omitempty"`

	// if set to true and the query contains a LIMIT clause, then the result will have an extra attribute with the sub-attributes
	// stats and fullCount, { ... , "extra": { "stats": { "fullCount": 123 } } }. The fullCount attribute will contain the number
	// of documents in the result before the last LIMIT in the query was applied. It can be used to count the number of documents
	// that match certain filter criteria, but only return a subset of them, in one go. It is thus similar to MySQL's SQL_CALC_FOUND_ROWS hint.
	// Note that setting the option will disable a few LIMIT optimizations and may lead to more documents being processed, and
	// thus make queries run longer. Note that the fullCount attribute will only be present in the result if the query has a LIMIT clause
	// and the LIMIT clause is actually used in the query.
	FullCount bool `json:"fullCount,omitempty"`

	// The maximum number of operations after which an intermediate commit is performed automatically.
	IntermediateCommitCount *int `json:"intermediateCommitCount,omitempty"`

	// The maximum total size of operations after which an intermediate commit is performed automatically.
	IntermediateCommitSize *int `json:"intermediateCommitSize,omitempty"`

	// A threshold for the maximum number of OR sub-nodes in the internal representation of an AQL FILTER condition.
	// Yon can use this option to limit the computation time and memory usage when converting complex AQL FILTER
	// conditions into the internal DNF (disjunctive normal form) format. FILTER conditions with a lot of logical
	// branches (AND, OR, NOT) can take a large amount of processing time and memory. This query option limits
	// the computation time and memory usage for such conditions.
	//
	// Once the threshold value is reached during the DNF conversion of a FILTER condition, the conversion is aborted,
	// and the query continues with a simplified internal representation of the condition,
	// which cannot be used for index lookups.
	//
	// You can set the threshold globally instead of per query with the --query.max-dnf-condition-members startup option.
	MaxDNFConditionMembers *int `json:"maxDNFConditionMembers,omitempty"`

	// The number of execution nodes in the query plan after that stack splitting is performed to avoid a potential
	// stack overflow. Defaults to the configured value of the startup option `--query.max-nodes-per-callstack`.
	// This option is only useful for testing and debugging and normally does not need any adjustment.
	MaxNodesPerCallstack *int `json:"maxNodesPerCallstack,omitempty"`

	// Limits the maximum number of plans that are created by the AQL query optimizer.
	MaxNumberOfPlans *int `json:"maxNumberOfPlans,omitempty"`

	// MaxRuntime specify the timeout which can be used to kill a query on the server after the specified
	// amount in time. The timeout value is specified in seconds. A value of 0 means no timeout will be enforced.
	MaxRuntime float64 `json:"maxRuntime,omitempty"`

	// The transaction size limit in bytes.
	MaxTransactionSize *int `json:"maxTransactionSize,omitempty"`

	// Limits the maximum number of warnings a query will return. The number of warnings a query will return is limited
	// to 10 by default, but that number can be increased or decreased by setting this attribute.
	MaxWarningCount *int `json:"maxWarningCount,omitempty"`

	// Optimizer contains options related to the query optimizer.
	Optimizer QuerySubOptionsOptimizer `json:"optimizer,omitempty"`

	// Profile If set to 1, then the additional query profiling information is returned in the profile sub-attribute
	// of the extra return attribute, unless the query result is served from the query cache.
	// If set to 2, the query includes execution stats per query plan node in stats.nodes
	// sub-attribute of the extra return attribute.
	// Additionally, the query plan is returned in the extra.plan sub-attribute.
	Profile uint `json:"profile,omitempty"`

	// UsePlanCache controls whether execution plans are stored in and retrieved from the AQL query plan cache.
	// Introduced in ArangoDB v3.12.4.
	UsePlanCache bool `json:"usePlanCache,omitempty"`

	// SatelliteSyncWait allows to configure how long a DBServer will have time to bring the SatelliteCollections
	// involved in the query into sync. The default value is 60.0 (seconds). When the max time has been reached the query will be stopped.
	// Enterprise Edition; from v3.12.5 onward also available in Community Edition.
	SatelliteSyncWait float64 `json:"satelliteSyncWait,omitempty"`

	// Let AQL queries (especially graph traversals) treat collection to which a user has no access rights for as if
	// these collections are empty. Instead of returning a forbidden access error, your queries execute normally.
	// This is intended to help with certain use-cases: A graph contains several collections and different users
	// execute AQL queries on that graph. You can naturally limit the accessible results by changing the access rights
	// of users on collections.
	//
	// SkipInaccessibleCollections: Enterprise Edition; from v3.12.5 onward also available in Community Edition.
	SkipInaccessibleCollections *bool `json:"skipInaccessibleCollections,omitempty"`

	// This option allows queries to store intermediate and final results temporarily on disk if the amount of memory
	// used (in bytes) exceeds the specified value. This is used for decreasing the memory usage during the query execution.
	//
	// This option only has an effect on queries that use the SORT operation but without a LIMIT, and if you enable
	//the spillover feature by setting a path for the directory to store the temporary data in with
	// the --temp.intermediate-results-path startup option.
	//
	// Default value: 128MB.
	SpillOverThresholdMemoryUsage *int `json:"spillOverThresholdMemoryUsage,omitempty"`

	// This option allows queries to store intermediate and final results temporarily on disk if the number of rows
	// produced by the query exceeds the specified value. This is used for decreasing the memory usage during the query
	// execution. In a query that iterates over a collection that contains documents, each row is a document, and in
	// a query that iterates over temporary values (i.e. FOR i IN 1..100), each row is one of such temporary values.
	//
	// This option only has an effect on queries that use the SORT operation but without a LIMIT, and if you enable
	// the spillover feature by setting a path for the directory to store the temporary data in with
	// the --temp.intermediate-results-path startup option.
	//
	// Default value: 5000000 rows.
	SpillOverThresholdNumRows *int `json:"spillOverThresholdNumRows,omitempty"`

	// Specify true and the query will be executed in a streaming fashion. The query result is not stored on
	// the server, but calculated on the fly. Beware: long-running queries will need to hold the collection
	// locks for as long as the query cursor exists. When set to false a query will be executed right away in
	// its entirety.
	Stream bool `json:"stream,omitempty"`

	/* Not officially documented options, please use them with care. */

	// [unofficial] Legacy alias for maxNumberOfPlans kept for compatibility with older examples/docs.
	// Prefer MaxNumberOfPlans.
	MaxPlans int `json:"maxPlans,omitempty"`

	// [unofficial] ShardId query option
	ShardIds []string `json:"shardIds,omitempty"`

	// [unofficial] This query option can be used in complex queries in case the query optimizer cannot
	// automatically detect that the query can be limited to only a single server (e.g. in a Disjoint SmartGraph case).
	ForceOneShardAttributeValue *string `json:"forceOneShardAttributeValue,omitempty"`
}

type QueryOptions struct {
	// Set this to true to allow the Coordinator to ask any shard replica for the data, not only the shard leader.
	// This may result in “dirty reads”.
	// This option is ignored if this operation is part of a DatabaseTransaction (TransactionID option).
	// The header set when creating the transaction decides about dirty reads for the entire transaction,
	// not the individual read operations.
	AllowDirtyReads *bool `json:"-"`

	// To make this operation a part of a Stream Transaction, set this header to the transaction ID returned by the
	// DatabaseTransaction.BeginTransaction() method.
	TransactionID string `json:"-"`

	// Indicates whether the number of documents in the result set should be returned in the "count" attribute of the result.
	// Calculating the "count" attribute might have a performance impact for some queries in the future so this option is
	// turned off by default, and "count" is only returned when requested.
	Count bool `json:"count,omitempty"`

	// maximum number of result documents to be transferred from the server to the client in one roundtrip.
	// If this attribute is not set, a server-controlled default value will be used. A batchSize value of 0 is disallowed.
	BatchSize int `json:"batchSize,omitempty"`

	// flag to determine whether the AQL query cache shall be used. If set to false, then any query cache lookup
	// will be skipped for the query. If set to true, it will lead to the query cache being checked for the query
	// if the query cache mode is either on or demand.
	Cache bool `json:"cache,omitempty"`

	// the maximum number of memory (measured in bytes) that the query is allowed to use. If set, then the query will fail
	// with error "resource limit exceeded" in case it allocates too much memory. A value of 0 indicates that there is no memory limit.
	MemoryLimit int64 `json:"memoryLimit,omitempty"`

	// The time-to-live for the cursor (in seconds). The cursor will be removed on the server automatically after the specified
	// amount of time. This is useful to ensure garbage collection of cursors that are not fully fetched by clients.
	// If not set, a server-defined value will be used.
	TTL float64 `json:"ttl,omitempty"`

	// key/value pairs representing the bind parameters.
	BindVars map[string]interface{} `json:"bindVars,omitempty"`
	Options  QuerySubOptions        `json:"options,omitempty"`
}

func (q *QueryOptions) modifyRequest(r connection.Request) error {
	if q == nil {
		return nil
	}

	if q.AllowDirtyReads != nil {
		r.AddHeader(HeaderDirtyReads, boolToString(*q.AllowDirtyReads))
	}

	if q.TransactionID != "" {
		r.AddHeader(HeaderTransaction, q.TransactionID)
	}

	return nil
}

// QuerySubOptionsOptimizer describes optimization's settings for AQL queries.
type QuerySubOptionsOptimizer struct {
	// A list of to-be-included or to-be-excluded optimizer rules can be put into this attribute,
	// telling the optimizer to include or exclude specific rules.
	// To disable a rule, prefix its name with a -, to enable a rule, prefix it with a +.
	// There is also a pseudo-rule all, which will match all optimizer rules.
	Rules []string `json:"rules,omitempty"`
}

type QueryRequest struct {
	Query string `json:"query"`
}

type ExplainQueryOptimizerOptions struct {
	// A list of to-be-included or to-be-excluded optimizer rules can be put into this attribute,
	// telling the optimizer to include or exclude specific rules.
	//  To disable a rule, prefix its name with a "-", to enable a rule, prefix it with a "+".
	// There is also a pseudo-rule "all", which matches all optimizer rules. "-all" disables all rules.
	Rules []string `json:"rules,omitempty"`
}

type ExplainQueryOptions struct {
	// If set to true, all possible execution plans will be returned.
	// The default is false, meaning only the optimal plan will be returned.
	AllPlans bool `json:"allPlans,omitempty"`

	// When set to true, the explain request will fail on warnings instead of returning them.
	FailOnWarning *bool `json:"failOnWarning,omitempty"`

	// If set to true and the query contains a LIMIT clause, the response can include fullCount information.
	FullCount bool `json:"fullCount,omitempty"`

	// An optional maximum number of plans that the optimizer is allowed to generate.
	// Setting this attribute to a low value allows to put a cap on the amount of work the optimizer does.
	MaxNumberOfPlans *int `json:"maxNumberOfPlans,omitempty"`

	// Threshold for stack splitting to avoid deep call stacks during planning.
	MaxNodesPerCallstack *int `json:"maxNodesPerCallstack,omitempty"`

	// Limits the maximum number of warnings returned by the explain operation.
	MaxWarningCount *int `json:"maxWarningCount,omitempty"`

	// If set to 1 or 2, returns additional profiling-related information in the explain response.
	Profile uint `json:"profile,omitempty"`

	// Controls whether execution plans are stored in and retrieved from the AQL query plan cache.
	// Introduced in ArangoDB v3.12.4.
	UsePlanCache bool `json:"usePlanCache,omitempty"`

	// Options related to the query optimizer.
	Optimizer ExplainQueryOptimizerOptions `json:"optimizer,omitempty"`
}

type ExplainQueryResultExecutionNodeRaw map[string]interface{}

type ExplainQueryResultExecutionCollection struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type ExplainQueryResultExecutionVariable struct {
	ID                           int    `json:"id"`
	Name                         string `json:"name"`
	IsDataFromCollection         bool   `json:"isDataFromCollection"`
	IsFullDocumentFromCollection bool   `json:"isFullDocumentFromCollection"`
}

type ExplainQueryResultPlan struct {
	// Execution nodes of the plan.
	NodesRaw []ExplainQueryResultExecutionNodeRaw `json:"nodes,omitempty"`

	// List of rules the optimizer applied
	Rules []string `json:"rules,omitempty"`

	// List of collections used in the query
	Collections []ExplainQueryResultExecutionCollection `json:"collections,omitempty"`

	// List of variables used in the query (note: this may contain internal variables created by the optimizer)
	Variables []ExplainQueryResultExecutionVariable `json:"variables,omitempty"`

	// The total estimated cost for the plan. If there are multiple plans, the optimizer will choose the plan with the lowest total cost
	EstimatedCost float64 `json:"estimatedCost,omitempty"`

	// The estimated number of results.
	EstimatedNrItems int `json:"estimatedNrItems,omitempty"`
}

type ExplainQueryResultExecutionStats struct {
	RulesExecuted   int     `json:"rulesExecuted,omitempty"`
	RulesSkipped    int     `json:"rulesSkipped,omitempty"`
	PlansCreated    int     `json:"plansCreated,omitempty"`
	PeakMemoryUsage uint64  `json:"peakMemoryUsage,omitempty"`
	ExecutionTime   float64 `json:"executionTime,omitempty"`
}

type ExplainQueryResult struct {
	Plan  ExplainQueryResultPlan   `json:"plan,omitempty"`
	Plans []ExplainQueryResultPlan `json:"plans,omitempty"`

	// List of warnings that occurred during optimization or execution plan creation
	Warnings []string `json:"warnings,omitempty"`

	// Info about optimizer statistics
	Stats ExplainQueryResultExecutionStats `json:"stats,omitempty"`

	// Cacheable states whether the query results can be cached on the server if the query result cache were used.
	// This attribute is not present when allPlans is set to true.
	Cacheable *bool `json:"cacheable,omitempty"`
}

type QueryProperties struct {
	Enabled                     *bool    `json:"enabled"`
	TrackSlowQueries            *bool    `json:"trackSlowQueries"`
	TrackBindVars               *bool    `json:"trackBindVars"`
	MaxSlowQueries              *int     `json:"maxSlowQueries"`
	SlowQueryThreshold          *float64 `json:"slowQueryThreshold"`
	SlowStreamingQueryThreshold *float64 `json:"slowStreamingQueryThreshold"`
	MaxQueryStringLength        *int     `json:"maxQueryStringLength"`
}

// RunningAQLQuery describes a single entry in the list of running AQL queries or the list of slow AQL queries.
// Slow queries include an additional attribute ExitCode (error code / errorNum).
type RunningAQLQuery struct {
	// The unique identifier of the query.
	Id *string `json:"id,omitempty"`
	// The database in which the query is running.
	Database *string `json:"database,omitempty"`
	// The user who executed the query.
	// This is the user who executed the query, not the user who is currently running the
	User *string `json:"user,omitempty"`
	// The query string.
	// This is the AQL query string that was executed.
	Query *string `json:"query,omitempty"`
	// The bind variables used in the query.
	BindVars *map[string]interface{} `json:"bindVars,omitempty"`
	// The time when the query started executing.
	// This is the time when the query started executing on the server.
	Started *string `json:"started,omitempty"`
	// The time when the query was last updated.
	// This is the time when the query was last updated on the server.
	RunTime *float64 `json:"runTime,omitempty"`
	// The PeakMemoryUsage is the peak memory usage of the query in bytes.
	PeakMemoryUsage *uint64 `json:"peakMemoryUsage,omitempty"`
	// The State of the query.
	// This is the current state of the query, e.g. "running", "finished", "executing", etc.
	State *string `json:"state,omitempty"`
	// The stream option indicates whether the query is executed in streaming mode.
	Stream *bool `json:"stream,omitempty"`
	// Indicates whether the query modifies data.
	ModificationQuery *bool `json:"modificationQuery,omitempty"`
	// The number of query warnings that occurred.
	Warnings *int `json:"warnings,omitempty"`
	// ExitCode is the error code (errorNum) for slow queries; 0 on success. Present when listing slow queries.
	ExitCode *int `json:"exitCode,omitempty"`
}

type Flags struct {
	// CanBeDisabled indicates whether the query can be disabled.
	CanBeDisabled *bool `json:"canBeDisabled,omitempty"`
	// CanBeExecuted indicates whether the query can be executed.
	CanCreateAdditionalPlans *bool `json:"canCreateAdditionalPlans,omitempty"`
	//ClusterOnly indicates whether the query is only available in a cluster environment.
	ClusterOnly *bool `json:"clusterOnly,omitempty"`
	// DisabledByDefault indicates whether the query is disabled by default.
	// This means that the query is not executed unless explicitly enabled.
	DisabledByDefault *bool `json:"disabledByDefault,omitempty"`
	// EnterpriseOnly indicates whether the query was historically Enterprise-only (from v3.12.5 onward also in Community Edition).
	EnterpriseOnly *bool `json:"enterpriseOnly,omitempty"`
	// Hidden indicates whether the query is hidden from the user.
	Hidden *bool `json:"hidden,omitempty"`
}

type OptimizerRules struct {
	// Name of the optimizer rule.
	Name  string `json:"name,omitempty"`
	Flags `json:"flags,omitempty"`
}

// CacheRespObject holds fields common to plan cache and query cache entries.
// Used inline by QueryPlanCacheRespObject and QueryCacheEntriesRespObject.
type CacheRespObject struct {
	// BindVars are the bind variables used in the query.
	BindVars map[string]interface{} `json:"bindVars,omitempty"`
	// DataSources is a list of data sources used in the query.
	DataSources *[]string `json:"dataSources,omitempty"`
	// Hash is the plan cache key.
	Hash *string `json:"hash,omitempty"`
	// Hits is the number of times the cached plan has been utilized so far.
	Hits *uint32 `json:"hits,omitempty"`
	// Query is the AQL query string.
	Query *string `json:"query,omitempty"`
}

// QueryPlanCacheRespObject represents one entry from GET _api/query-plan-cache.
type QueryPlanCacheRespObject struct {
	CacheRespObject `json:",inline"`
	// QueryHash is the hash of the AQL query string.
	QueryHash *uint64 `json:"queryHash,omitempty"`
	// FullCount indicates whether the query result contains the full count of documents.
	FullCount *bool `json:"fullCount,omitempty"`
	// Created is the time when the query plan has been added to the cache.
	Created *string `json:"created,omitempty"`
	// MemoryUsage is the memory usage of the cached plan in bytes.
	// This is the amount of memory used by the cached plan on the server.
	MemoryUsage *uint64 `json:"memoryUsage,omitempty"`
}

type QueryCacheEntriesRespObject struct {
	CacheRespObject `json:",inline"`
	// Result is the number of documents in the query result.
	Results *uint32 `json:"results,omitempty"`
	// RunTime is the time it took to execute the query in seconds.
	RunTime string `json:"runTime,omitempty"`
	// Size is the size of the query result in bytes.
	Size *uint64 `json:"size,omitempty"`
	// Started is the time when the query has been started.
	// Date and time at which the query result has been added to the cache.
	Started *string `json:"started,omitempty"`
}

type QueryCacheProperties struct {
	// IncludeSystem indicates whether the query cache includes system collections.
	IncludeSystem *bool `json:"includeSystem,omitempty"`
	// MaxEntrySize is the maximum size of a single query cache entry in bytes.
	MaxEntrySize *uint64 `json:"maxEntrySize,omitempty"`
	// MaxResults is the maximum number of results that can be stored in the query cache.
	MaxResults *uint16 `json:"maxResults,omitempty"`
	// MaxResultsSize is the maximum size of the query cache in bytes.
	MaxResultsSize *uint64 `json:"maxResultsSize,omitempty"`
	// Mode is the query cache mode.
	// The mode can be one of the following values:
	// "on" - the query cache is enabled and will be used for all queries.
	// "off" - the query cache is disabled and will not be used for any queries.
	// "demand" - the query cache is enabled, but will only be used for queries that explicitly request it.
	Mode *string `json:"mode,omitempty"`
}

// Deprecated: User-defined AQL functions rely on server-side JavaScript and are planned to be removed in ArangoDB v4.0.
type UserDefinedFunctionObject struct {
	// Code is the JavaScript function body as a string.
	Code *string `json:"code"`

	// Name is the fully qualified name of the user-defined function, including namespace.
	Name *string `json:"name"`

	// IsDeterministic indicates whether the function always produces the same output for identical input.
	IsDeterministic *bool `json:"isDeterministic"`
}
