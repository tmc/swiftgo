package swiftasync_test

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/tmc/swiftgo/swiftasync"
)

func ExamplePlan_Validate() {
	plan := swiftasync.Plan{
		Symbol: "$s4Math5fetchySSSiYaKF",
		Args:   1,
		Result: swiftasync.ResultString,
		Throws: true,
	}
	fmt.Println(plan.Validate() == nil)
	// Output:
	// true
}

func ExampleNewStream() {
	items := []int{1, 2, 3}
	i := 0
	s := swiftasync.NewStream(
		func(ctx context.Context) (int, bool, error) {
			if i >= len(items) {
				return 0, false, nil
			}
			v := items[i]
			i++
			return v, true, nil
		},
		nil,
		nil,
	)
	doubled := s.Map(func(v int) (int, error) {
		return v * 2, nil
	})
	defer doubled.Close()

	for v, err := range doubled.All(context.Background()) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(v)
	}
	// Output:
	// 2
	// 4
	// 6
}

func ExampleNewByteReader() {
	data := []byte("hello")
	i := 0
	s := swiftasync.NewStream(
		func(ctx context.Context) (byte, bool, error) {
			if i >= len(data) {
				return 0, false, nil
			}
			b := data[i]
			i++
			return b, true, nil
		},
		nil,
		nil,
	)
	r := swiftasync.NewByteReader(context.Background(), s)
	defer r.Close()

	got, err := io.ReadAll(r)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(got))
	// Output:
	// hello
}
