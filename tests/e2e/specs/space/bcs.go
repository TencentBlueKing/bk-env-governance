package space

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	e2eclient "github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

func extAPIMock(t testctx.T) *setup.MockExtAPIServer {
	t.Helper()
	mock := setup.CurrentMockExtAPIServer()
	require.NotNil(t, mock)
	return mock
}

func jsonStringSlice(payload map[string]interface{}, key string) []string {
	raw, ok := payload[key]
	if !ok || raw == nil {
		return nil
	}
	items, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case string:
			out = append(out, v)
		case map[string]interface{}:
			if code, ok := v["projectCode"].(string); ok && code != "" {
				out = append(out, code)
			}
		}
	}
	return out
}

func waitForGradeManager(t testctx.T, mock *setup.MockExtAPIServer, name string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if mock.HasGradeManager(name) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	require.Fail(t, fmt.Sprintf("timeout waiting for IAM grade manager %s", name))
}

func waitForUserGroupMember(
	t testctx.T,
	mock *setup.MockExtAPIServer,
	groupID int,
	user string,
	timeout time.Duration,
) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, id := range mock.UserGroupMembers(groupID) {
			if id == user {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	require.Fail(t, fmt.Sprintf("timeout waiting for IAM member %s in group %d", user, groupID))
}

func createSpacePayloadWithBcs(sourceType, projectCode, projectName string) map[string]interface{} {
	payload := fixtures.NewSpacePayload()
	bcs := map[string]interface{}{
		"sourceType":  sourceType,
		"projectCode": projectCode,
	}
	if projectName != "" {
		bcs["projectName"] = projectName
	}
	payload["bcsProject"] = bcs
	return payload
}

func createSpacePayloadForNewBcs(projectName string) (payload map[string]interface{}, spaceName, projectCode string) {
	payload = fixtures.NewSpacePayload()
	spaceName = payload["name"].(string)
	projectCode = "bkenv-" + spaceName
	payload["bcsProject"] = map[string]interface{}{
		"sourceType":  "create",
		"projectCode": projectCode,
		"projectName": projectName,
	}
	return payload, spaceName, projectCode
}

func cleanupSpace(t testctx.T, spaceID string) {
	t.Helper()
	c := e2e.NewClient()
	t.Cleanup(func() {
		if spaceID != "" {
			_, _ = c.Space.Delete(context.Background(), spaceID, true)
		}
	})
}

func spaceIDFromCreate(t testctx.T, respJSON map[string]interface{}) string {
	t.Helper()
	space := getMap(t, respJSON, "space")
	spaceID := getString(t, space, "spaceId")
	require.NotEmpty(t, spaceID)
	return spaceID
}

// TestSpace_ListAuthorizedBcsProjects_MissingBkBizId 缺 bkBizId 时拒绝。
func TestSpace_ListAuthorizedBcsProjects_MissingBkBizId(t testctx.T) {
	client := e2e.NewClient()
	resp, err := client.Space.ListAuthorizedBcsProjects(context.Background(), 0)
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_ListAuthorizedBcsProjects_FilterByBiz 授权列表按业务过滤。
func TestSpace_ListAuthorizedBcsProjects_FilterByBiz(t testctx.T) {
	mock := extAPIMock(t)
	suffix := fixtures.RandomSuffix()
	biz1Code := "e2e-auth-biz1-" + suffix
	biz9Code := "e2e-auth-biz9-" + suffix
	mock.AddAuthorizedProject(setup.MockExtAPIProject{
		ProjectID: "pid-" + biz1Code, ProjectCode: biz1Code, ProjectName: "Biz1", BusinessID: "1",
	})
	mock.AddAuthorizedProject(setup.MockExtAPIProject{
		ProjectID: "pid-" + biz9Code, ProjectCode: biz9Code, ProjectName: "Biz9", BusinessID: "9",
	})

	client := e2e.NewClient()
	ctx := context.Background()

	biz1, err := client.Space.ListAuthorizedBcsProjects(ctx, 1)
	require.NoError(t, err)
	codes1 := jsonStringSlice(biz1.JSON, "projects")
	require.Contains(t, codes1, biz1Code)
	for _, code := range codes1 {
		require.NotEqual(t, biz9Code, code)
	}

	biz9, err := client.Space.ListAuthorizedBcsProjects(ctx, 9)
	require.NoError(t, err)
	codes9 := jsonStringSlice(biz9.JSON, "projects")
	require.Contains(t, codes9, biz9Code)
	for _, code := range codes9 {
		require.NotEqual(t, biz1Code, code)
	}
}

// TestSpace_Create_OmitBcsProject 省略 bcsProject 即不指定，不写关联、不调 UpdateProject / IAM。
func TestSpace_Create_OmitBcsProject(t testctx.T) {
	mock := extAPIMock(t)
	client := e2e.NewClient()
	ctx := context.Background()
	updatesBefore := len(mock.UpdateProjectCalls())

	resp, err := client.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	spaceID := spaceIDFromCreate(t, resp.JSON)
	cleanupSpace(t, spaceID)

	got, err := client.Space.Get(ctx, spaceID)
	require.NoError(t, err)
	require.Empty(t, jsonStringSlice(getMap(t, got.JSON, "space"), "bcsProjectCodes"))
	require.Equal(t, updatesBefore, len(mock.UpdateProjectCalls()))
	time.Sleep(300 * time.Millisecond)
	require.False(t, mock.HasGradeManager("bkenv-"+spaceID))
	require.False(t, mock.HasUserGroup("space("+spaceID+")-admin"))
}

// TestSpace_Create_BindExisting 绑定已有：写关联、零 UpdateProject、零 IAM。
func TestSpace_Create_BindExisting(t testctx.T) {
	mock := extAPIMock(t)
	code := "e2e-bind-" + fixtures.RandomSuffix()
	mock.AddAuthorizedProject(setup.MockExtAPIProject{
		ProjectID: "pid-" + code, ProjectCode: code, ProjectName: "Bind Me", BusinessID: "1",
	})
	updatesBefore := len(mock.UpdateProjectCalls())

	client := e2e.NewClient()
	ctx := context.Background()
	resp, err := client.Space.Create(ctx, createSpacePayloadWithBcs("bind", code, ""))
	require.NoError(t, err)
	spaceID := spaceIDFromCreate(t, resp.JSON)
	cleanupSpace(t, spaceID)

	got, err := client.Space.Get(ctx, spaceID)
	require.NoError(t, err)
	require.Equal(t, []string{code}, jsonStringSlice(getMap(t, got.JSON, "space"), "bcsProjectCodes"))

	listed, err := client.Environment.ListBcsProjects(ctx, spaceID)
	require.NoError(t, err)
	require.Equal(t, []string{code}, jsonStringSlice(listed.JSON, "projects"))

	require.Equal(t, updatesBefore, len(mock.UpdateProjectCalls()))
	time.Sleep(300 * time.Millisecond)
	require.False(t, mock.HasGradeManager("bkenv-"+spaceID))
	require.False(t, mock.HasUserGroup("space("+spaceID+")-admin"))
}

// TestSpace_Create_OccupiedProjectCodeRejected 新建标识占用则拒绝且空间不落库。
func TestSpace_Create_OccupiedProjectCodeRejected(t testctx.T) {
	mock := extAPIMock(t)
	client := e2e.NewCookieClient()
	ctx := context.Background()
	payload, name, code := createSpacePayloadForNewBcs("Occupied")
	mock.OccupyProjectCode(code)

	resp, err := client.Space.Create(ctx, payload)
	require.Error(t, err)
	require.NotEqual(t, http.StatusOK, getStatusCode(resp))

	listed, err := client.Space.ListWithOptions(ctx, 1, 20, &e2eclient.ListOptions{Keyword: name})
	require.NoError(t, err)
	for _, item := range jsonSpaces(listed.JSON) {
		require.NotEqual(t, name, item)
	}
}

func jsonSpaces(payload map[string]interface{}) []string {
	raw, ok := payload["spaces"]
	if !ok || raw == nil {
		return nil
	}
	items, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if name, ok := m["name"].(string); ok {
			out = append(out, name)
		}
	}
	return out
}

// TestSpace_Create_NewBcsProject_UpdateProjectAndIAM 新建成功后 BCS 收到 UpdateProject，IAM 授权且创建者在组内。
func TestSpace_Create_NewBcsProject_UpdateProjectAndIAM(t testctx.T) {
	mock := extAPIMock(t)
	client := e2e.NewCookieClient()
	ctx := context.Background()
	payload, spaceName, code := createSpacePayloadForNewBcs("E2E Created")
	updatesBefore := len(mock.UpdateProjectCalls())

	resp, err := client.Space.Create(ctx, payload)
	require.NoError(t, err)
	spaceID := spaceIDFromCreate(t, resp.JSON)
	cleanupSpace(t, spaceID)

	got, err := client.Space.Get(ctx, spaceID)
	require.NoError(t, err)
	require.Equal(t, []string{code}, jsonStringSlice(getMap(t, got.JSON, "space"), "bcsProjectCodes"))

	calls := mock.UpdateProjectCalls()
	require.Equal(t, updatesBefore+1, len(calls))
	last := calls[len(calls)-1]
	require.Equal(t, "pid-"+code, last.ProjectID)
	require.Equal(t, "1", last.BusinessID)
	require.Equal(t, "k8s", last.Kind)
	require.True(t, last.UseBKRes)

	waitForGradeManager(t, mock, "bkenv-"+spaceName, 10*time.Second)
	require.True(t, mock.HasUserGroup("space("+spaceName+")-admin"))
	require.Contains(t, mock.GrantedActionIDs(), "project_view")
	groupID := mock.LastUserGroupID()
	require.NotEqual(t, 0, groupID)
	waitForUserGroupMember(t, mock, groupID, "e2e-user", 10*time.Second)
}

// TestSpace_Create_UpdateProjectFailStillReturnsSpace UpdateProject 失败仍返回空间。
func TestSpace_Create_UpdateProjectFailStillReturnsSpace(t testctx.T) {
	mock := extAPIMock(t)
	mock.SetUpdateProjectFail(true)
	t.Cleanup(func() { mock.SetUpdateProjectFail(false) })

	client := e2e.NewCookieClient()
	ctx := context.Background()
	payload, _, code := createSpacePayloadForNewBcs("E2E UpdateFail")

	resp, err := client.Space.Create(ctx, payload)
	require.NoError(t, err)
	spaceID := spaceIDFromCreate(t, resp.JSON)
	cleanupSpace(t, spaceID)

	got, err := client.Space.Get(ctx, spaceID)
	require.NoError(t, err)
	require.Equal(t, []string{code}, jsonStringSlice(getMap(t, got.JSON, "space"), "bcsProjectCodes"))
}

// TestSpace_Create_IAMFailStillReturnsSpace IAM 失败仍返回空间。
func TestSpace_Create_IAMFailStillReturnsSpace(t testctx.T) {
	mock := extAPIMock(t)
	mock.SetIAMFail(true)
	t.Cleanup(func() { mock.SetIAMFail(false) })

	client := e2e.NewCookieClient()
	ctx := context.Background()
	payload, _, _ := createSpacePayloadForNewBcs("E2E IAMFail")

	resp, err := client.Space.Create(ctx, payload)
	require.NoError(t, err)
	spaceID := spaceIDFromCreate(t, resp.JSON)
	cleanupSpace(t, spaceID)
	time.Sleep(300 * time.Millisecond)
	require.False(t, mock.HasGradeManager("bkenv-"+spaceID))
}

// TestSpace_AddMember_SyncsIAMUserGroup 加 space_admin 后用户组同步新成员。
func TestSpace_AddMember_SyncsIAMUserGroup(t testctx.T) {
	mock := extAPIMock(t)
	client := e2e.NewCookieClient()
	ctx := context.Background()
	payload, spaceName, _ := createSpacePayloadForNewBcs("E2E MemberSync")

	resp, err := client.Space.Create(ctx, payload)
	require.NoError(t, err)
	spaceID := spaceIDFromCreate(t, resp.JSON)
	cleanupSpace(t, spaceID)

	waitForGradeManager(t, mock, "bkenv-"+spaceName, 10*time.Second)
	groupID := mock.LastUserGroupID()
	waitForUserGroupMember(t, mock, groupID, "e2e-user", 10*time.Second)

	memberPayload := fixtures.NewMemberPayload("space_admin", "space", nil)
	userID := memberPayload["userId"].(string)
	memberPayload["userName"] = userID
	_, err = client.Member.Add(ctx, spaceID, memberPayload)
	require.NoError(t, err)

	waitForUserGroupMember(t, mock, groupID, userID, 10*time.Second)
}

// TestEnvironment_BcsProjectRefAndUpdateRejected 环境可引用或不指定；更新无法改引用。
func TestEnvironment_BcsProjectRefAndUpdateRejected(t testctx.T) {
	mock := extAPIMock(t)
	code := "e2e-envref-" + fixtures.RandomSuffix()
	mock.AddAuthorizedProject(setup.MockExtAPIProject{
		ProjectID: "pid-" + code, ProjectCode: code, ProjectName: "Env Ref", BusinessID: "1",
	})

	client := e2e.NewClient()
	ctx := context.Background()
	resp, err := client.Space.Create(ctx, createSpacePayloadWithBcs("bind", code, ""))
	require.NoError(t, err)
	spaceID := spaceIDFromCreate(t, resp.JSON)
	cleanupSpace(t, spaceID)

	omitPayload := fixtures.NewEnvironmentPayload()
	omitResp, err := client.Environment.Create(ctx, spaceID, omitPayload)
	require.NoError(t, err)
	omitEnv := getMap(t, omitResp.JSON, "environment")
	omitID := getString(t, omitEnv, "environmentId")
	require.Equal(t, "", getStringOptional(omitEnv, "bcsProjectCode"))
	t.Cleanup(func() { _, _ = client.Environment.DeleteWithForce(ctx, spaceID, omitID, true) })

	badPayload := fixtures.NewEnvironmentPayload()
	badPayload["bcsProject"] = map[string]interface{}{"projectCode": "not-bound-" + fixtures.RandomSuffix()}
	badResp, err := client.Environment.Create(ctx, spaceID, badPayload)
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(badResp))

	refPayload := fixtures.NewEnvironmentPayload()
	refPayload["bcsProject"] = map[string]interface{}{"projectCode": code}
	refResp, err := client.Environment.Create(ctx, spaceID, refPayload)
	require.NoError(t, err)
	refEnv := getMap(t, refResp.JSON, "environment")
	refID := getString(t, refEnv, "environmentId")
	require.Equal(t, code, getString(t, refEnv, "bcsProjectCode"))
	t.Cleanup(func() { _, _ = client.Environment.DeleteWithForce(ctx, spaceID, refID, true) })

	updateResp, err := client.Environment.Update(ctx, spaceID, refID, map[string]interface{}{
		"displayName": "E2E Environment Updated",
		"bcsProject":  map[string]interface{}{"projectCode": "should-not-apply"},
	})
	if err == nil {
		updated := getMap(t, updateResp.JSON, "environment")
		require.Equal(t, code, getString(t, updated, "bcsProjectCode"))
	}
	got, err := client.Environment.Get(ctx, spaceID, refID)
	require.NoError(t, err)
	require.Equal(t, code, getString(t, getMap(t, got.JSON, "environment"), "bcsProjectCode"))
}
