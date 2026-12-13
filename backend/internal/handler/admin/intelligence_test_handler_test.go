package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type intelligenceTestKeyOptionsRepo struct {
	service.IntelligenceTestRepository
	userID int64
	called bool
	items  []*service.IntelligenceTestAPIKeyOption
}

func (r *intelligenceTestKeyOptionsRepo) ListAPIKeyOptions(_ context.Context, userID int64) ([]*service.IntelligenceTestAPIKeyOption, error) {
	r.called = true
	r.userID = userID
	return r.items, nil
}

func TestIntelligenceTestListAPIKeysUsesAuthenticatedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &intelligenceTestKeyOptionsRepo{items: []*service.IntelligenceTestAPIKeyOption{
		{ID: 7, Name: "My key", KeyPrefix: "sk-own12", Status: service.StatusActive, GroupName: "My group"},
	}}
	svc := service.NewIntelligenceTestService(repo, nil, nil, nil, nil, nil)
	handler := NewIntelligenceTestHandler(svc)
	router := gin.New()
	router.GET("/api-keys", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 23})
		handler.ListAPIKeys(c)
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api-keys?user_id=99", nil))

	require.Equal(t, http.StatusOK, recorder.Code)
	require.True(t, repo.called)
	require.Equal(t, int64(23), repo.userID, "client parameters must not select another user's keys")
	var items []*service.IntelligenceTestAPIKeyOption
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &items))
	require.Equal(t, repo.items, items)
}

func TestIntelligenceTestListAPIKeysRejectsMissingIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, subject := range map[string]*middleware.AuthSubject{
		"missing":  nil,
		"zero":     {UserID: 0},
		"negative": {UserID: -1},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &intelligenceTestKeyOptionsRepo{}
			svc := service.NewIntelligenceTestService(repo, nil, nil, nil, nil, nil)
			handler := NewIntelligenceTestHandler(svc)
			router := gin.New()
			router.GET("/api-keys", func(c *gin.Context) {
				if subject != nil {
					c.Set(string(middleware.ContextKeyUser), *subject)
				}
				handler.ListAPIKeys(c)
			})

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api-keys?user_id=23", nil))

			require.Equal(t, http.StatusUnauthorized, recorder.Code)
			require.False(t, repo.called, "missing identity must never trigger a key lookup")
		})
	}
}
