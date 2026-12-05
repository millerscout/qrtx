package objstore_test

import (
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki/objstore"
	"github.com/millerscout/qrtx/src/core/wiki/objstore/objstoretest"
)

func TestMemBucketConformance(t *testing.T) {
	objstoretest.Run(t, func(t *testing.T) objstore.Bucket { return &objstore.MemBucket{} })
}
