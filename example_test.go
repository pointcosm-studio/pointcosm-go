package pointcosm_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	pointcosm "github.com/pointcosm-studio/pointcosm-go"
)

func Example() {
	client, err := pointcosm.NewFromClientCredentials(
		pointcosm.Credentials{
			AuthBaseURL:  os.Getenv("POINTCOSM_AUTH_URL"),
			ClientID:     os.Getenv("POINTCOSM_CLIENT_ID"),
			ClientSecret: os.Getenv("POINTCOSM_CLIENT_SECRET"),
			Resource:     os.Getenv("POINTCOSM_RESOURCE"),
		},
		pointcosm.Options{BaseURL: "https://api.pointcosm.cn"},
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()
	products, err := client.Train.ListProducts(ctx, pointcosm.PageParams{Limit: 20})
	if err != nil {
		log.Fatal(err)
	}
	created, err := client.Storage.CreateAsset(ctx, pointcosm.AssetCreateIn{
		ProductID: products.Items[0].ID,
		Name:      "building-a",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(created.Asset.ID)
}

func ExampleAPIError() {
	client, _ := pointcosm.New(os.Getenv("POINTCOSM_TOKEN"), pointcosm.Options{BaseURL: "https://api.pointcosm.cn"})

	_, err := client.Train.GetTask(context.Background(), "00000000-0000-0000-0000-000000000000")
	var apiErr *pointcosm.APIError
	switch {
	case errors.Is(err, pointcosm.ErrAuthorization):
		fmt.Println("not allowed")
	case errors.As(err, &apiErr):
		fmt.Println(apiErr.Code, apiErr.RequestID)
	case errors.Is(err, pointcosm.ErrTimeout):
		fmt.Println("timed out")
	}
}

func ExampleLiveCosmAPI_CreateRoom() {
	client, _ := pointcosm.New(os.Getenv("POINTCOSM_TOKEN"), pointcosm.Options{BaseURL: "https://api.pointcosm.ai"})
	ctx := context.Background()

	spaces, err := client.Spaces.ListSpaces(ctx, pointcosm.ListSpacesParams{
		SourceTaskID: os.Getenv("TASK_ID"),
		Status:       "ready",
	})
	if err != nil {
		log.Fatal(err)
	}
	if len(spaces.Items) == 0 {
		return
	}
	room, err := client.LiveCosm.CreateRoom(ctx,
		pointcosm.StreamSessionCreateIn{SpaceID: spaces.Items[0].ID, DurationHours: 1},
		"order-0123456789abcdef",
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(room.ID, room.Status)
}

func ExampleSpacesAPI_CreateFileDownloadURL() {
	client, _ := pointcosm.New(os.Getenv("POINTCOSM_TOKEN"), pointcosm.Options{BaseURL: "https://api.pointcosm.cn"})
	ctx := context.Background()

	task, err := client.Train.GetTask(ctx, os.Getenv("TASK_ID"))
	if err != nil || task.SpaceID == nil {
		return
	}
	files, err := client.Spaces.ListFiles(ctx, *task.SpaceID)
	if err != nil || len(files.Items) == 0 {
		return
	}
	download, err := client.Spaces.CreateFileDownloadURL(ctx, *task.SpaceID, pointcosm.SpaceFileDownloadIn{
		Role: pointcosm.Ptr(files.Items[0].Role),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(download.FileName, download.URL.Reveal())
}
