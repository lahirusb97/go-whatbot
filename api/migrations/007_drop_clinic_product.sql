-- The Personal Doctor Clinic product no longer exists: its chats become unclassified again.
UPDATE conversation_prefs SET product = '' WHERE product = 'clinic';
