package orchestrator

import (
	"context"
	"fmt"
	"time"
)

// BookSeatWithLock uses a distributed lock (SETNX) to prevent two users booking the same seat.
func (o *CinemaOrchestrator) BookSeatWithLock(ctx context.Context, seatID string, userID string) error {
	lockKey := fmt.Sprintf("lock:seat:%s", seatID)

	// Keep lock 5s
	acquired, err := o.rdb.SetNX(ctx, lockKey, userID, 5*time.Second).Result()
	if err != nil {
		return err
	}

	if !acquired {
		return fmt.Errorf("Seat %s is occupied, please try again!", seatID)
	}

	defer o.rdb.Del(ctx, lockKey)

	fmt.Printf("[LOCK ACQUIRED] User %s is occupying seat %s...\n", userID, seatID)
	time.Sleep(2 * time.Second)
	fmt.Printf("[BOOKED SUCCESS] User %s booked seat %s\n", userID, seatID)

	return nil
}
