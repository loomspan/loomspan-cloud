package cloudbackend

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
)

type catalogStore struct{ root string }

func (store catalogStore) read(namespace string) (applicationclient.NamespaceCatalog, error) {
	if !skillidentity.ValidNamespace(namespace) {
		return applicationclient.NamespaceCatalog{}, errors.New("invalid catalog namespace")
	}
	root, err := os.OpenRoot(store.root)
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	defer root.Close()
	file, err := root.Open(namespace + ".json")
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > applicationclient.NamespaceCatalogMaxBytes {
		return applicationclient.NamespaceCatalog{}, errors.New("invalid catalog file")
	}
	body, err := io.ReadAll(io.LimitReader(file, applicationclient.NamespaceCatalogMaxBytes+1))
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	if len(body) > applicationclient.NamespaceCatalogMaxBytes {
		return applicationclient.NamespaceCatalog{}, errors.New("catalog exceeds the response limit")
	}
	return applicationclient.DecodeNamespaceCatalog(body, namespace)
}

func (store catalogStore) prepare(body []byte) (string, error) {
	file, err := os.CreateTemp(store.root, ".catalog-*")
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(body)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func (store catalogStore) replace(namespace, prepared string) error {
	if !skillidentity.ValidNamespace(namespace) {
		return errors.New("invalid catalog namespace")
	}
	return os.Rename(prepared, filepath.Join(store.root, namespace+".json"))
}
