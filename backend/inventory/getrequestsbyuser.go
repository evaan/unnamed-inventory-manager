package inventory

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gitlab.com/evaandev/unnamed-inventory-manager/auth"
	"gorm.io/gorm"
)

// @Summary		Get Requests for user
// @Description	Get requests information for the logged in user
// @Tags			Request
// @Accept			json
// @Success		200		"Request information retrieved"
// @Failure		401		"User is not authorized or not valid"
// @Failure		500		"Error retrieving requests"
// @Router			/user-requests [get]
func GetRequestsByUser(c *gin.Context, db *gorm.DB) {
	user, err := auth.GetUser(c)
	if err != nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	requests := make([]Request, 0)

	if err := db.Where("user_id = ?", user.ID).Find(&requests).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Error retrieving request information",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"requests": requests,
	})
}
