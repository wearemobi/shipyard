package core

import (
	"context"
	"fmt"
	"strings"
)

// Link crea un enlace direccional validando tipo, auto-enlace y sprint único vigente.
func (a *App) Link(ctx context.Context, srcKey string, linkType LinkType, dstKey string) (*Link, error) {
	srcKey = strings.TrimSpace(srcKey)
	dstKey = strings.TrimSpace(dstKey)
	if srcKey == "" || dstKey == "" {
		return nil, fmt.Errorf("link: empty source or destination key: %w", ErrInvalidInput)
	}
	if !isValidLinkType(linkType) {
		return nil, fmt.Errorf("link %q -> %q: invalid link type %q: %w", srcKey, dstKey, linkType, ErrInvalidInput)
	}

	var result *Link
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		src, err := tx.GetObjectByKey(ctx, srcKey)
		if err != nil {
			return fmt.Errorf("resolve source %q: %w", srcKey, err)
		}
		dst, err := tx.GetObjectByKey(ctx, dstKey)
		if err != nil {
			return fmt.Errorf("resolve destination %q: %w", dstKey, err)
		}
		if err := validateLink(src, dst, linkType); err != nil {
			return fmt.Errorf("link %q -> %q: %w", srcKey, dstKey, err)
		}

		if linkType == LinkLinksTo && dst.Type == TypeSprint {
			if err := replaceSprintLink(ctx, tx, src, dst); err != nil {
				return fmt.Errorf("link %q -> %q: %w", srcKey, dstKey, err)
			}
		}

		link, err := insertLink(ctx, tx, src.ID, dst.ID, linkType, now)
		if err != nil {
			return err
		}
		result = link

		summary := fmt.Sprintf("%s %s %s", src.Key, linkType, dst.Key)
		return insertActivity(ctx, tx, &src.ID, actor, "link", nil, nil, nil, &summary, now)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Unlink elimina un enlace existente y registra el evento.
func (a *App) Unlink(ctx context.Context, srcKey string, linkType LinkType, dstKey string) error {
	srcKey = strings.TrimSpace(srcKey)
	dstKey = strings.TrimSpace(dstKey)
	if srcKey == "" || dstKey == "" {
		return fmt.Errorf("unlink: empty source or destination key: %w", ErrInvalidInput)
	}
	if !isValidLinkType(linkType) {
		return fmt.Errorf("unlink %q -> %q: invalid link type %q: %w", srcKey, dstKey, linkType, ErrInvalidInput)
	}

	return a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		src, err := tx.GetObjectByKey(ctx, srcKey)
		if err != nil {
			return fmt.Errorf("resolve source %q: %w", srcKey, err)
		}
		dst, err := tx.GetObjectByKey(ctx, dstKey)
		if err != nil {
			return fmt.Errorf("resolve destination %q: %w", dstKey, err)
		}

		if err := tx.DeleteLink(ctx, src.ID, linkType, dst.ID); err != nil {
			return fmt.Errorf("unlink %q -> %q: %w", srcKey, dstKey, err)
		}

		summary := fmt.Sprintf("%s %s %s", src.Key, linkType, dst.Key)
		return insertActivity(ctx, tx, &src.ID, actor, "unlink", nil, nil, nil, &summary, now)
	})
}

func validateLink(src *Object, dst *Object, linkType LinkType) error {
	if !isValidLinkType(linkType) {
		return fmt.Errorf("invalid link type %q: %w", linkType, ErrInvalidInput)
	}

	switch linkType {
	case LinkLinksTo:
		return nil
	case LinkBlocks, LinkDuplicates:
		if src.ID == dst.ID {
			return fmt.Errorf("self link is not allowed for %q: %w", linkType, ErrInvalidInput)
		}
	case LinkSupersedes:
		if src.ID == dst.ID {
			return fmt.Errorf("self link is not allowed for %q: %w", linkType, ErrInvalidInput)
		}
		if src.Type != dst.Type {
			return fmt.Errorf("supersedes requires the same type, got %q and %q: %w", src.Type, dst.Type, ErrInvalidInput)
		}
	}
	return nil
}

// replaceSprintLink elimina el enlace links_to previo a cualquier sprint del mismo origen.
func replaceSprintLink(ctx context.Context, tx Transaction, src *Object, dst *Object) error {
	links, err := tx.ListLinks(ctx, src.ID)
	if err != nil {
		return fmt.Errorf("list links for %q: %w", src.Key, err)
	}

	for _, link := range links {
		if link.SrcOID != src.ID || link.LinkType != LinkLinksTo || link.DstOID == dst.ID {
			continue
		}
		other, err := tx.GetObjectByID(ctx, link.DstOID)
		if err != nil {
			return fmt.Errorf("resolve linked object %q: %w", link.DstOID, err)
		}
		if other.Type != TypeSprint {
			continue
		}
		if err := tx.DeleteLink(ctx, src.ID, LinkLinksTo, other.ID); err != nil {
			return fmt.Errorf("replace sprint link %q -> %q: %w", src.Key, other.Key, err)
		}
	}
	return nil
}
