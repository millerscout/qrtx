package objstore_test

import (
	"testing"

	"github.com/millerscout/qrtx/wiki/objstore"
	"github.com/millerscout/qrtx/wiki/objstore/objstoretest"
)

func TestMemBucketConformance(t *testing.T) {
	objstoretest.Run(t, func(t *testing.T) objstore.Bucket { return &objstore.MemBucket{} })
}
