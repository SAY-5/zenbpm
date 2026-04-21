package e2e

import (
	"net/http"
	"testing"
	"time"

	"github.com/pbinitiative/zenbpm/pkg/ptr"
	"github.com/pbinitiative/zenbpm/pkg/zenclient"
	"github.com/stretchr/testify/require"
)

func TestGlobalJobsPagination(t *testing.T) {
	t.Parallel()
	const paginationTestJobType = "pagination-test-job"
	var instanceKeys []int64

	RunPaginationTests(t, PaginationTestConfig{
		EndpointName: "GET /jobs",
		Setup: func(t *testing.T) (cleanup func()) {
			def, err := deployGetUniqueDefinition(t, "pagination-test-service-task.bpmn")
			require.NoError(t, err)
			require.NotZero(t, def.Key)

			for i := 0; i < 11; i++ {
				instance, err := createProcessInstance(t, &def.Key, map[string]any{})
				require.NoError(t, err)
				instanceKeys = append(instanceKeys, instance.Key)
			}

			jobType := paginationTestJobType
			require.Eventually(t, func() bool {
				resp, err := app.restClient.GetJobsWithResponse(t.Context(),
					&zenclient.GetJobsParams{
						JobType: &jobType,
						Size:    ptr.To(int32(100)),
					})
				if err != nil || resp.JSON200 == nil {
					return false
				}
				count := 0
				for _, p := range resp.JSON200.Partitions {
					count += len(p.Items)
				}
				return count >= 11
			}, 10*time.Second, 200*time.Millisecond, "all 11 jobs of type %q should appear", paginationTestJobType)

			return func() {
				for _, key := range instanceKeys {
					app.restClient.CancelProcessInstanceWithResponse(t.Context(), key) //nolint:errcheck
				}
			}
		},
		FetchPage: func(t *testing.T, page, size int) (int, int, int, int) {
			jobType := paginationTestJobType
			resp, err := app.restClient.GetJobsWithResponse(t.Context(),
				&zenclient.GetJobsParams{
					JobType: &jobType,
					Page:    ptr.To(int32(page)),
					Size:    ptr.To(int32(size)),
				})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode())
			require.NotNil(t, resp.JSON200)

			count := 0
			for _, p := range resp.JSON200.Partitions {
				count += len(p.Items)
			}
			return count, resp.JSON200.TotalCount, resp.JSON200.Page, resp.JSON200.Size
		},
		Scenarios: []PageScenario{
			{
				PageSize: 5,
				Pages: []PageExpectation{
					{Page: 1, ExpectedCount: 5},
					{Page: 2, ExpectedCount: 5},
					{Page: 3, ExpectedCount: 1},
				},
				TotalCount:     11,
				TotalCountMode: ExactCount,
			},
		},
	})
}

func TestProcessInstanceJobsPagination(t *testing.T) {
	t.Parallel()
	const jobCount = 11
	var subInstanceKey int64

	RunPaginationTests(t, PaginationTestConfig{
		EndpointName: "GET /process-instances/{key}/jobs",
		Setup: func(t *testing.T) (cleanup func()) {
			def, err := deployGetUniqueDefinition(t, "pagination-test-parallel-service-task.bpmn")
			require.NoError(t, err)
			require.NotZero(t, def.Key)

			collection := make([]string, jobCount)
			for i := range collection {
				collection[i] = "item"
			}
			instance, err := createProcessInstance(t, &def.Key, map[string]any{
				"testInputCollection": collection,
			})
			require.NoError(t, err)
			parentKey := instance.Key

			jobTypeName := "pagination-parallel-job"
			require.Eventually(t, func() bool {
				resp, err := app.restClient.GetJobsWithResponse(t.Context(),
					&zenclient.GetJobsParams{
						JobType: &jobTypeName,
						Size:    ptr.To(int32(100)),
					})
				if err != nil || resp.JSON200 == nil {
					return false
				}
				count := 0
				for _, p := range resp.JSON200.Partitions {
					for _, j := range p.Items {
						if subInstanceKey == 0 {
							subInstanceKey = j.ProcessInstanceKey
						}
						if j.ProcessInstanceKey == subInstanceKey {
							count++
						}
					}
				}
				return count >= jobCount
			}, 10*time.Second, 200*time.Millisecond, "all %d jobs should appear", jobCount)

			require.NotZero(t, subInstanceKey, "sub-instance key must be set after jobs appear")

			return func() {
				app.restClient.CancelProcessInstanceWithResponse(t.Context(), parentKey) //nolint:errcheck
			}
		},
		FetchPage: func(t *testing.T, page, size int) (int, int, int, int) {
			resp, err := app.restClient.GetProcessInstanceJobsWithResponse(t.Context(),
				subInstanceKey,
				&zenclient.GetProcessInstanceJobsParams{
					Page: ptr.To(int32(page)),
					Size: ptr.To(int32(size)),
				})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode())
			require.NotNil(t, resp.JSON200)
			return len(resp.JSON200.Items), resp.JSON200.TotalCount, resp.JSON200.Page, resp.JSON200.Size
		},
		Scenarios: []PageScenario{
			{
				PageSize: 5,
				Pages: []PageExpectation{
					{Page: 1, ExpectedCount: 5},
					{Page: 2, ExpectedCount: 5},
					{Page: 3, ExpectedCount: 1},
				},
				TotalCount:     jobCount,
				TotalCountMode: ExactCount,
			},
		},
	})
}
