package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"
	"gitlab.com/evaandev/unnamed-inventory-manager/auth"
	"gitlab.com/evaandev/unnamed-inventory-manager/inventory"
	"gitlab.com/evaandev/unnamed-inventory-manager/routes"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"gopkg.in/gomail.v2"
	"gorm.io/gorm"
)

func newInventoryRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()

	db := newTestDB(t)
	oauthCfg := &oauth2.Config{
		ClientID:     "test-client",
		ClientSecret: "test-secret",
		RedirectURL:  "http://localhost/callback",
		Endpoint:     google.Endpoint,
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	var dialer *gomail.Dialer
	if err := routes.Register(router, db, oauthCfg, dialer, testFrontendURL); err != nil {
		t.Fatal(err)
	}
	return router, db
}

func createTestItem(t *testing.T, db *gorm.DB, quantity int32, needRequest bool) inventory.Item {
	t.Helper()
	item := inventory.Item{
		ID:               uuid.New(),
		ItemName:         "Resistor 4.7k",
		Quantity:         quantity,
		Manufacturer:     "Test Manufacturer",
		ManufacturerPart: "RC0805-4K7",
		NeedRequest:      needRequest,
		DistributorPart:  "DIGI-123",
		DistributorURL:   "https://example.com/distributor",
		DataSheetURL:     "https://example.com/datasheet",
		Description:      "Test description",
	}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	return item
}

func decodeInventoryBody(t *testing.T, response *httptest.ResponseRecorder, target interface{}) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatal(err)
	}
}

func TestGetItemsEmpty(t *testing.T) {
	router, _ := newInventoryRouter(t)
	response := makeRequest(router, http.MethodGet, "/items", "", "")
	requireStatus(t, response, http.StatusOK)
	assertJSON(t, response, gin.H{"items": []inventory.Item{}})
}

func TestGetItems(t *testing.T) {
	router, db := newInventoryRouter(t)
	first := createTestItem(t, db, 50, false)
	second := createTestItem(t, db, 0, true)

	response := makeRequest(router, http.MethodGet, "/items", "", "")
	requireStatus(t, response, http.StatusOK)
	var body struct {
		Items []inventory.Item
	}
	decodeInventoryBody(t, response, &body)
	if len(body.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(body.Items))
	}
	seen := map[uuid.UUID]bool{}
	for _, item := range body.Items {
		seen[item.ID] = true
	}
	if !seen[first.ID] || !seen[second.ID] {
		t.Errorf("expected both items in response")
	}
}

func TestGetItemsExcludesDeletedItems(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	if err := db.Delete(&item).Error; err != nil {
		t.Fatal(err)
	}
	response := makeRequest(router, http.MethodGet, "/items", "", "")
	requireStatus(t, response, http.StatusOK)
	assertJSON(t, response, gin.H{"items": []inventory.Item{}})
}

func TestGetItem(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)

	response := makeRequest(router, http.MethodGet, "/items/"+item.ID.String(), "", "")
	requireStatus(t, response, http.StatusOK)
	var body struct {
		Item inventory.Item
	}
	decodeInventoryBody(t, response, &body)
	if body.Item.ID != item.ID || body.Item.Quantity != 50 {
		t.Errorf("unexpected item: %+v", body.Item)
	}
}

func TestGetUnknownAndInvalidItem(t *testing.T) {
	t.Run("unknown", func(t *testing.T) {
		router, _ := newInventoryRouter(t)
		response := makeRequest(router, http.MethodGet, "/items/"+uuid.New().String(), "", "")
		requireStatus(t, response, http.StatusNotFound)
	})
	t.Run("invalid", func(t *testing.T) {
		router, _ := newInventoryRouter(t)
		response := makeRequest(router, http.MethodGet, "/items/invalid", "", "")
		requireStatus(t, response, http.StatusBadRequest)
	})
}

func TestCreateItem(t *testing.T) {
	router, db := newInventoryRouter(t)
	_, token := newTestSession(t, db)
	body := `{"itemName":"Resistor 4.7k","quantity":0,"manufacturer":"Test Manufacturer","manufacturerPart":"RC0805-4K7","needRequest":true,"distributorPart":"DIGI-123","distributorURL":"https://example.com/distributor","dataSheetURL":"https://example.com/datasheet","description":"Test description","logDescription":"Initial stock"}`
	response := makeRequest(router, http.MethodPost, "/items", body, token)
	requireStatus(t, response, http.StatusCreated)

	var envelope struct {
		Item inventory.Item
	}
	decodeInventoryBody(t, response, &envelope)

	var stored inventory.Item
	if err := db.First(&stored, "id = ?", envelope.Item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Quantity != 0 || !stored.NeedRequest {
		t.Errorf("unexpected stored item: %+v", stored)
	}
	var log inventory.Changelog
	if err := db.First(&log, "item_id = ?", envelope.Item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if log.Action != inventory.ItemCreated || log.Quantity != 0 || log.Description != "Initial stock" {
		t.Errorf("unexpected changelog: %+v", log)
	}
}

func TestCreateItemMinimumFields(t *testing.T) {
	router, db := newInventoryRouter(t)
	_, token := newTestSession(t, db)
	body := `{"itemName":"LED Red","quantity":12,"manufacturer":"Kingbright","manufacturerPart":"WP7113ID"}`
	response := makeRequest(router, http.MethodPost, "/items", body, token)
	requireStatus(t, response, http.StatusCreated)
}

func TestCreateItemMissingRequiredFields(t *testing.T) {
	bodies := []string{
		`{"quantity":12,"manufacturer":"Kingbright","manufacturerPart":"WP7113ID"}`,
		`{"itemName":"LED Red","manufacturer":"Kingbright","manufacturerPart":"WP7113ID"}`,
		`{"itemName":"LED Red","quantity":12,"manufacturerPart":"WP7113ID"}`,
		`{"itemName":"LED Red","quantity":12,"manufacturer":"Kingbright"}`,
		`{"itemName":"","quantity":12,"manufacturer":"Kingbright","manufacturerPart":"WP7113ID"}`,
	}
	for _, body := range bodies {
		router, db := newInventoryRouter(t)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodPost, "/items", body, token)
		requireStatus(t, response, http.StatusBadRequest)
	}
}

func TestCreateItemNegativeQuantity(t *testing.T) {
	router, db := newInventoryRouter(t)
	_, token := newTestSession(t, db)
	body := `{"itemName":"LED Red","quantity":-1,"manufacturer":"Kingbright","manufacturerPart":"WP7113ID"}`
	response := makeRequest(router, http.MethodPost, "/items", body, token)
	requireStatus(t, response, http.StatusBadRequest)
}

func TestCreateItemUnauthenticated(t *testing.T) {
	router, _ := newInventoryRouter(t)
	body := `{"itemName":"LED Red","quantity":12,"manufacturer":"Kingbright","manufacturerPart":"WP7113ID"}`
	response := makeRequest(router, http.MethodPost, "/items", body, "")
	requireStatus(t, response, http.StatusUnauthorized)
}

func TestUpdateItemIncreaseQuantity(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	_, token := newTestSession(t, db)
	response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"quantity":55,"logDescription":"Received restock"}`, token)
	requireStatus(t, response, http.StatusOK)

	var stored inventory.Item
	if err := db.First(&stored, "id = ?", item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Quantity != 55 {
		t.Fatalf("expected quantity 55, got %d", stored.Quantity)
	}
	var log inventory.Changelog
	if err := db.Where("item_id = ?", item.ID).Last(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.Action != inventory.ItemAdded || log.Quantity != 5 || log.Description != "Received restock" {
		t.Errorf("unexpected changelog: %+v", log)
	}
}

func TestUpdateItemDecreaseQuantity(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	_, token := newTestSession(t, db)
	response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"quantity":45,"logDescription":"Used in assembly"}`, token)
	requireStatus(t, response, http.StatusOK)
	var log inventory.Changelog
	if err := db.Where("item_id = ?", item.ID).Last(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.Action != inventory.ItemTaken || log.Quantity != -5 {
		t.Errorf("unexpected changelog: %+v", log)
	}
}

func TestUpdateItemMetadata(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	_, token := newTestSession(t, db)
	body := `{"itemName":"Changed name","manufacturer":"Changed manufacturer","itemDescription":"Changed description"}`
	response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), body, token)
	requireStatus(t, response, http.StatusOK)

	var stored inventory.Item
	if err := db.First(&stored, "id = ?", item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.ItemName != "Changed name" || stored.Manufacturer != "Changed manufacturer" || stored.Description != "Changed description" || stored.Quantity != 50 {
		t.Errorf("unexpected stored item: %+v", stored)
	}
}

func TestUpdateItemSameQuantity(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	_, token := newTestSession(t, db)
	response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"quantity":50}`, token)
	requireStatus(t, response, http.StatusOK)
	var log inventory.Changelog
	if err := db.Where("item_id = ?", item.ID).Last(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.Action != inventory.ItemModified || log.Quantity != 0 {
		t.Errorf("unexpected changelog: %+v", log)
	}
}

func TestUpdateItemEmptyAndNegative(t *testing.T) {
	t.Run("empty body", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		item := createTestItem(t, db, 50, false)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{}`, token)
		requireStatus(t, response, http.StatusBadRequest)
	})
	t.Run("log description only", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		item := createTestItem(t, db, 50, false)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"logDescription":"No change"}`, token)
		requireStatus(t, response, http.StatusBadRequest)
	})
	t.Run("negative quantity", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		item := createTestItem(t, db, 50, false)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"quantity":-1}`, token)
		requireStatus(t, response, http.StatusBadRequest)
	})
}

func TestUpdateUnknownAndInvalidItem(t *testing.T) {
	t.Run("unknown", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodPut, "/items/"+uuid.New().String(), `{"quantity":1}`, token)
		requireStatus(t, response, http.StatusNotFound)
	})
	t.Run("invalid", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodPut, "/items/invalid", `{"quantity":1}`, token)
		requireStatus(t, response, http.StatusBadRequest)
	})
}

func TestUpdateItemUnauthenticated(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"quantity":55}`, "")
	requireStatus(t, response, http.StatusUnauthorized)
}

func TestDeleteItem(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	_, token := newTestSession(t, db)
	response := makeRequest(router, http.MethodDelete, "/items/"+item.ID.String(), "", token)
	requireStatus(t, response, http.StatusNoContent)

	var deleted inventory.Item
	if err := db.Unscoped().First(&deleted, "id = ?", item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !deleted.DeletedAt.Valid {
		t.Error("item was not soft-deleted")
	}
	var log inventory.Changelog
	if err := db.Where("item_id = ?", item.ID).Last(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.Action != inventory.ItemDeleted || log.Quantity != -50 {
		t.Errorf("unexpected changelog: %+v", log)
	}
}

func TestDeleteUnknownAndInvalidItem(t *testing.T) {
	t.Run("unknown", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodDelete, "/items/"+uuid.New().String(), "", token)
		requireStatus(t, response, http.StatusNotFound)
	})
	t.Run("invalid", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodDelete, "/items/invalid", "", token)
		requireStatus(t, response, http.StatusBadRequest)
	})
}

func TestDeleteItemUnauthenticated(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, false)
	response := makeRequest(router, http.MethodDelete, "/items/"+item.ID.String(), "", "")
	requireStatus(t, response, http.StatusUnauthorized)
}

func TestGetLogsEmpty(t *testing.T) {
	router, _ := newInventoryRouter(t)
	response := makeRequest(router, http.MethodGet, "/logs", "", "")
	requireStatus(t, response, http.StatusOK)
	assertJSON(t, response, gin.H{"items": []inventory.Changelog{}})
}

func TestGetLogs(t *testing.T) {
	router, db := newInventoryRouter(t)
	user, _ := newTestSession(t, db)
	item := createTestItem(t, db, 50, false)
	logs := []inventory.Changelog{
		{UserID: uuid.UUID(user.ID), ItemID: item.ID, Quantity: 50, Action: inventory.ItemCreated, ChangeTime: time.Now()},
		{UserID: uuid.UUID(user.ID), ItemID: item.ID, Quantity: 5, Action: inventory.ItemAdded, ChangeTime: time.Now()},
		{UserID: uuid.UUID(user.ID), ItemID: item.ID, Quantity: -3, Action: inventory.ItemTaken, ChangeTime: time.Now()},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatal(err)
	}
	response := makeRequest(router, http.MethodGet, "/logs", "", "")
	requireStatus(t, response, http.StatusOK)
	var body struct {
		Items []inventory.Changelog
	}
	decodeInventoryBody(t, response, &body)
	if len(body.Items) != 3 {
		t.Fatalf("expected 3 logs, got %d", len(body.Items))
	}
}

func TestRestrictedItemCreatesRequest(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, true)
	_, token := newTestSession(t, db)
	response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"quantity":55,"logDescription":"Need more"}`, token)
	requireStatus(t, response, http.StatusAccepted)

	var stored inventory.Item
	if err := db.First(&stored, "id = ?", item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Quantity != 50 {
		t.Fatalf("restricted item changed before approval: %d", stored.Quantity)
	}
	var request inventory.Request
	if err := db.Where("item_id = ?", item.ID).Last(&request).Error; err != nil {
		t.Fatal(err)
	}
	if request.Approved != inventory.RequestPending || request.Closed {
		t.Errorf("unexpected request: %+v", request)
	}
	if request.OldQuantity != 50 || request.ProposedQuantity == nil || *request.ProposedQuantity != 55 {
		t.Errorf("unexpected proposed quantity: %+v", request)
	}
}

func TestAdministratorUpdatesRestrictedItemDirectly(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, true)
	_, adminToken := newTestSession(t, db, auth.PermissionAdministrator)
	response := makeRequest(router, http.MethodPut, "/items/"+item.ID.String(), `{"quantity":60}`, adminToken)
	requireStatus(t, response, http.StatusOK)

	var count int64
	if err := db.Model(&inventory.Request{}).Where("item_id = ?", item.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected no request, got %d", count)
	}
}

func TestGetRequestsByUser(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, true)
	user, token := newTestSession(t, db)
	otherUser, _ := newTestSession(t, db)
	requests := []inventory.Request{
		{UserID: uuid.UUID(user.ID), ItemID: item.ID, OldQuantity: 50, Action: inventory.ItemAdded, ChangeTime: time.Now(), Approved: inventory.RequestPending},
		{UserID: uuid.UUID(otherUser.ID), ItemID: item.ID, OldQuantity: 50, Action: inventory.ItemAdded, ChangeTime: time.Now(), Approved: inventory.RequestPending},
	}
	if err := db.Create(&requests).Error; err != nil {
		t.Fatal(err)
	}
	response := makeRequest(router, http.MethodGet, "/user-requests", "", token)
	requireStatus(t, response, http.StatusOK)
	var body struct {
		Requests []inventory.Request
	}
	decodeInventoryBody(t, response, &body)
	if len(body.Requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(body.Requests))
	}
	if body.Requests[0].UserID != uuid.UUID(user.ID) {
		t.Errorf("returned another user's request")
	}
}

func TestGetRequestsAdminAndRegularUser(t *testing.T) {
	t.Run("admin empty", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		_, adminToken := newTestSession(t, db, auth.PermissionAdministrator)
		response := makeRequest(router, http.MethodGet, "/requests", "", adminToken)
		requireStatus(t, response, http.StatusOK)
		assertJSON(t, response, gin.H{"requests": []inventory.Request{}})
	})
	t.Run("regular forbidden", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		_, token := newTestSession(t, db)
		response := makeRequest(router, http.MethodGet, "/requests", "", token)
		requireStatus(t, response, http.StatusForbidden)
	})
	t.Run("disabled administrator forbidden", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		admin, token := newTestSession(t, db, auth.PermissionAdministrator)
		if err := db.Model(&admin).Update("disabled", true).Error; err != nil {
			t.Fatal(err)
		}
		response := makeRequest(router, http.MethodGet, "/requests", "", token)
		requireStatus(t, response, http.StatusForbidden)
	})
}

func TestApproveAndDenyRequest(t *testing.T) {
	t.Run("approve", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		item := createTestItem(t, db, 50, true)
		requester, _ := newTestSession(t, db)
		_, adminToken := newTestSession(t, db, auth.PermissionAdministrator)
		proposed := int32(55)
		description := "Approved restock"
		request := inventory.Request{
			UserID: uuid.UUID(requester.ID), ItemID: item.ID, OldQuantity: 50,
			ProposedQuantity: &proposed, Action: inventory.ItemAdded,
			ChangeTime: time.Now(), Approved: inventory.RequestPending, Description: &description,
		}
		if err := db.Create(&request).Error; err != nil {
			t.Fatal(err)
		}
		response := makeRequest(router, http.MethodPut, "/requests/"+strconv.Itoa(request.ID), `{"changeAuthorized":true}`, adminToken)
		requireStatus(t, response, http.StatusNoContent)

		var stored inventory.Item
		if err := db.First(&stored, "id = ?", item.ID).Error; err != nil {
			t.Fatal(err)
		}
		if stored.Quantity != 55 {
			t.Fatalf("expected quantity 55, got %d", stored.Quantity)
		}
		var updated inventory.Request
		if err := db.First(&updated, "id = ?", request.ID).Error; err != nil {
			t.Fatal(err)
		}
		if updated.Approved != inventory.RequestApproved || !updated.Closed {
			t.Errorf("unexpected request: %+v", updated)
		}
		var log inventory.Changelog
		if err := db.Where("item_id = ?", item.ID).Last(&log).Error; err != nil {
			t.Fatal(err)
		}
		if log.Action != inventory.ItemAdded || log.Quantity != 5 {
			t.Errorf("unexpected changelog: %+v", log)
		}
	})

	t.Run("deny", func(t *testing.T) {
		router, db := newInventoryRouter(t)
		item := createTestItem(t, db, 50, true)
		requester, _ := newTestSession(t, db)
		_, adminToken := newTestSession(t, db, auth.PermissionAdministrator)
		proposed := int32(55)
		request := inventory.Request{
			UserID: uuid.UUID(requester.ID), ItemID: item.ID, OldQuantity: 50,
			ProposedQuantity: &proposed, Action: inventory.ItemAdded,
			ChangeTime: time.Now(), Approved: inventory.RequestPending,
		}
		if err := db.Create(&request).Error; err != nil {
			t.Fatal(err)
		}
		response := makeRequest(router, http.MethodPut, "/requests/"+strconv.Itoa(request.ID), `{"changeAuthorized":false}`, adminToken)
		requireStatus(t, response, http.StatusNoContent)

		var stored inventory.Item
		if err := db.First(&stored, "id = ?", item.ID).Error; err != nil {
			t.Fatal(err)
		}
		if stored.Quantity != 50 {
			t.Fatalf("denied request changed quantity to %d", stored.Quantity)
		}
		var updated inventory.Request
		if err := db.First(&updated, "id = ?", request.ID).Error; err != nil {
			t.Fatal(err)
		}
		if updated.Approved != inventory.RequestDenied || !updated.Closed {
			t.Errorf("unexpected request: %+v", updated)
		}
	})
}

func TestClosedRequestCannotBeUpdatedAgain(t *testing.T) {
	router, db := newInventoryRouter(t)
	item := createTestItem(t, db, 50, true)
	requester, _ := newTestSession(t, db)
	_, adminToken := newTestSession(t, db, auth.PermissionAdministrator)
	request := inventory.Request{
		UserID: uuid.UUID(requester.ID), ItemID: item.ID, OldQuantity: 50,
		Action: inventory.ItemModified, ChangeTime: time.Now(),
		Approved: inventory.RequestDenied, Closed: true,
	}
	if err := db.Create(&request).Error; err != nil {
		t.Fatal(err)
	}
	response := makeRequest(router, http.MethodPut, "/requests/"+strconv.Itoa(request.ID), `{"changeAuthorized":true}`, adminToken)
	requireStatus(t, response, http.StatusBadRequest)
}
