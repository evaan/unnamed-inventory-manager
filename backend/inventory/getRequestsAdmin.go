package inventory

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gitlab.com/evaandev/unnamed-inventory-manager/auth"
	"gorm.io/gorm"
)

// @Summary		Get Requests
// @Description	Get requests information
// @Tags			Request
// @Accept			json
// @Success		200		"Request information retrieved"
// @Failure		401		"User is not valid (must be admin)"
// @Failure		500		"Error retrieving requests"
// @Router			/requests [get]
func GetRequestsAdmin(c *gin.Context, db *gorm.DB) {
	user, err := auth.GetUser(c)
	if err != nil {
		c.AbortWithStatus(http.StatusUnauthorized)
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

	requests := make([]Request, 0)

	if err := db.Find(&requests).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Error retrieving request information",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"requests": requests,
	})
}
