package inventory

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gitlab.com/evaandev/unnamed-inventory-manager/auth"
	"gopkg.in/gomail.v2"
	"gorm.io/gorm"
)

// @Summary		Update request
// @Description	Update request information
// @Tags			Request
// @Accept			json
// @Param			id		path	string				true	"Request ID"	Format(int)
// @Param			body	body	UpdateRequestForItem	true	"Response to the request (either true or false)"
// @Success		204		"request updated (returns object)"
// @Failure		401		"User is not valid (must be admin)"
// @Failure		500		"Failed to retrieve request, "
// @Router			/requests/{id} [put]
func UpdateRequest(c *gin.Context, db *gorm.DB, eDialer *gomail.Dialer) {
	user, err := auth.GetUser(c)
	if err != nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "No request selected",
		})
		return
	}

	isAdmin, err := auth.IsAdmin(db.WithContext(c.Request.Context()), user)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	if !isAdmin {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	requestId, err := strconv.Atoi(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request ID",
		})
		return
	}

	var itemRequest Request
	if err := db.First(&itemRequest, "id = ?", requestId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Item not found",
			})
			return
		}

		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve item",
		})
		return
	}

	if itemRequest.Closed {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Request for item has been closed.",
		})
		return
	}

	var req UpdateRequestForItem
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	newRequest := itemRequest
	newRequest.Closed = true
	if !req.ChangeAuthorized {
		newRequest.Approved = RequestDenied

		// send email to user
		// email.SendEmail(eDialer, "aw", "", "", "Your request for this item has been denied", "")
	} else {
		// request set as approved
		// change is done to item
		// change log is updated
		newRequest.Approved = RequestApproved

		var deltaQ int32
		deltaQ = 0
		if itemRequest.ProposedQuantity != nil {
			deltaQ = *itemRequest.ProposedQuantity - itemRequest.OldQuantity
		}

		newItem := createNewItem(UpdateItemReq{
			ItemName:         itemRequest.ProposedItemName,
			Quantity:         itemRequest.ProposedQuantity,
			Manufacturer:     itemRequest.ProposedManufacturer,
			ManufacturerPart: itemRequest.ProposedManufacturerPart,
			DistributorPart:  itemRequest.ProposedDistributorPart,
			DistributorURL:   itemRequest.ProposedDistributorURL,
			ItemDescription:  itemRequest.ProposedItemDescription,
			DataSheetURL:     itemRequest.ProposedDataSheetURL,
			LogDescription:   itemRequest.Description})

		var item Item
		if err := db.First(&item, "id = ?", itemRequest.ItemID).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to retrieve item",
			})
			return
		}

		if _, err := ModifyItem(db, itemRequest.UserID, item, newItem, deltaQ, itemRequest.Action, itemRequest.Description); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to update item",
			})
			return
		}

		// email is sent to user
		// email.SendEmail(eDialer, "aw", "", "", "Your request for this item has been approved", "")
	}

	if err := db.Model(&itemRequest).Updates(newRequest).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to update item",
		})
		return
	}

	c.JSON(http.StatusNoContent, gin.H{})
}
