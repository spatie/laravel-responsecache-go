package responsecache_test

import (
	"fmt"
	"net/http"
	"time"

	"github.com/spatie/laravel-responsecache-go"
)

func ExampleFor() {
	middleware := responsecache.For(10*time.Minute, "posts")
	fmt.Println(*middleware.Lifetime)
	fmt.Println(middleware.Tags)
	// Output:
	// 10m0s
	// [posts]
}

func ExampleRawBodySerializer() {
	serializer := responsecache.RawBodySerializer{}
	encoded, err := serializer.Serialize(responsecache.CachedResponse{
		Status: http.StatusOK,
		Header: http.Header{"Content-Type": {"text/plain"}},
		Body:   []byte("Hello from Spatie!"),
	})
	if err != nil {
		panic(err)
	}
	response, err := serializer.Deserialize(encoded)
	if err != nil {
		panic(err)
	}
	fmt.Println(response.Status, string(response.Body))
	// Output: 200 Hello from Spatie!
}
