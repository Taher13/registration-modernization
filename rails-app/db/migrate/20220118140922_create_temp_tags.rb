class CreateTempTags < ActiveRecord::Migration[7.0]
  def change
    create_table :temp_tags do |t|
      t.references :deal, null: false, foreign_key: true
      t.string :tag_number
      t.date :issued_on, null: false
      t.date :expires_on, null: false
      t.string :reason, null: false, default: "delivery"
      t.timestamps
    end
  end
end
