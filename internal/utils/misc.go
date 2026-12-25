package utils

import (
	"context"
	"encoding/json"
	"math/rand"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func CreateCode(mongoClient *mongo.Client) (string, error) {
	var result dtoschema.RunnerGroupSchema

	for {
		code := GenerateRandomString(10)
		filter := bson.M{"groupcode": code}
		err := mongoClient.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_GROUP_COLLECTION).FindOne(context.TODO(), filter).Decode(&result)
		if err == mongo.ErrNoDocuments {
			return code, nil
		}
		if err != nil {
			return "", err
		}
	}
}

func GenerateRandomString(length int) string {
	const letterBytes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	b := make([]byte, length)
	for i := range b {
		b[i] = letterBytes[rand.Intn(len(letterBytes))]
	}
	return string(b)
}

// GetUserData returns the user that the login middleware found for this request.
func GetUserData(c *gin.Context) (dto.UserData, error) {
	var userData dto.UserData
	err := json.Unmarshal([]byte(c.GetHeader("userData")), &userData)
	return userData, err
}

// SetUserData passes the user on to the handlers. Set replaces anything the phone sent in this header, Add would keep it.
func SetUserData(c *gin.Context, userData dto.UserData) error {
	data, err := json.Marshal(userData)
	if err != nil {
		return err
	}
	c.Request.Header.Set("userData", string(data))
	return nil
}

// AbortWithMessage stops the request with a message that the phone can show.
func AbortWithMessage(c *gin.Context, code int, message string) {
	c.AbortWithStatusJSON(code, dto.ErrorMessage{Message: message})
}
